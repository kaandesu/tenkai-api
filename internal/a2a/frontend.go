package a2a

import (
	"context"
	"fmt"
	"founders-toolkit-api/internal/config"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/a2aproject/a2a-go/a2a"
	"github.com/a2aproject/a2a-go/a2asrv"
	"github.com/a2aproject/a2a-go/a2asrv/eventqueue"
	"github.com/google/uuid"
	"github.com/nlpodyssey/openai-agents-go/agents"
	"github.com/openai/openai-go/v2"
)

const FrontendAgentPort = 9092

func promptsDir() string {
	if d := os.Getenv("PROMPTS_DIR"); d != "" {
		return d
	}
	return "./prompts"
}

func projectsDir() string {
	if d := os.Getenv("PROJECTS_DIR"); d != "" {
		return d
	}
	return "./projects"
}

func parseMessage(raw string) (planID, companyID, designDoc, plan, existingHTML string) {
	if strings.HasPrefix(raw, "PLAN_ID:") {
		nl := strings.IndexByte(raw, '\n')
		if nl == -1 {
			return strings.TrimPrefix(raw, "PLAN_ID:"), "", "", "", ""
		}
		planID = strings.TrimSpace(raw[len("PLAN_ID:"):nl])
		raw = raw[nl+1:]
	}

	if strings.HasPrefix(raw, "COMPANY_ID:") {
		nl := strings.IndexByte(raw, '\n')
		if nl == -1 {
			companyID = strings.TrimSpace(strings.TrimPrefix(raw, "COMPANY_ID:"))
			raw = ""
		} else {
			companyID = strings.TrimSpace(raw[len("COMPANY_ID:"):nl])
			raw = raw[nl+1:]
		}
	}

	const designStart = "---DESIGN_DOC---\n"
	const planSep = "\n---PLAN---\n"
	if idx := strings.Index(raw, designStart); idx != -1 {
		rest := raw[idx+len(designStart):]
		if pidx := strings.Index(rest, planSep); pidx != -1 {
			designDoc = strings.TrimSpace(rest[:pidx])
			plan = rest[pidx+len(planSep):]
		}
	} else {
		plan = raw
	}

	const htmlSep = "\n---EXISTING_HTML---\n"
	if idx := strings.Index(plan, htmlSep); idx != -1 {
		existingHTML = plan[idx+len(htmlSep):]
		plan = plan[:idx]
	}

	return
}

func savePrompt(planID, prompt string) {
	if planID == "" {
		return
	}
	dir := filepath.Join(promptsDir(), planID)
	if err := os.MkdirAll(dir, 0755); err != nil {
		log.Printf("[frontend-agent] could not create prompts dir %s: %v", dir, err)
		return
	}
	path := filepath.Join(dir, "prompt.txt")
	if err := os.WriteFile(path, []byte(prompt), 0644); err != nil {
		log.Printf("[frontend-agent] could not save prompt: %v", err)
		return
	}
	log.Printf("[frontend-agent] saved derived prompt to %s", path)
}

// injectWaitingListCode is a fallback: if the model ignored the WL instructions and WL_URL
// is missing from the generated HTML, this injects the waiting list script and wires it to
// the first form on the page before </body>.
func injectWaitingListCode(html, companyID string) string {
	if strings.Contains(html, "WL_URL") {
		return html
	}
	log.Printf("[frontend-agent] WARNING: model did not include waiting list code — injecting fallback")
	apiURL := config.APIBaseURL()
	script := fmt.Sprintf(`<script>
var WL_URL="%s/public/waiting-list";
var WL_CID=%s;
function wlSubmit(e,n,m,sEl,errEl,fEl){var b={company_id:WL_CID,email:e,source_url:window.location.href};if(n)b.name=n;if(m)b.message=m;fetch(WL_URL,{method:"POST",headers:{"Content-Type":"application/json"},body:JSON.stringify(b)}).then(function(r){if(r.ok){fEl.style.display="none";sEl.style.display="block";}else{errEl.textContent="Something went wrong. Please try again.";errEl.style.display="block";}}).catch(function(){errEl.textContent="Something went wrong. Please try again.";errEl.style.display="block";});}
document.addEventListener("DOMContentLoaded",function(){
  var form=document.querySelector("form");
  if(!form)return;
  var emailEl=form.querySelector('input[type="email"]');
  var nameEl=form.querySelector('input[type="text"]');
  var sEl=document.createElement("p");sEl.textContent="You're on the list!";sEl.style.display="none";sEl.style.color="green";
  var errEl=document.createElement("p");errEl.style.display="none";errEl.style.color="red";
  form.after(errEl);form.after(sEl);
  form.addEventListener("submit",function(ev){ev.preventDefault();wlSubmit(emailEl?emailEl.value:"",nameEl?nameEl.value:"","",sEl,errEl,form);});
});
</script>`, apiURL, companyID)

	idx := strings.LastIndex(html, "</body>")
	if idx == -1 {
		return html + script
	}
	return html[:idx] + script + html[idx:]
}

// SanitizeHTML cleans up the raw HTML output:
//  1. Strips markdown code fences if the model wrapped the output
//  2. Unescapes literal \n sequences if the response has no real newlines
//  3. Strips all HTML comments (<!-- ... -->) — they bloat the stored HTML and cause rendering issues
func SanitizeHTML(s string) string {
	s = strings.TrimSpace(s)

	if strings.HasPrefix(s, "```") {
		nl := strings.IndexByte(s, '\n')
		if nl != -1 {
			s = s[nl+1:]
		}
		if idx := strings.LastIndex(s, "```"); idx != -1 {
			s = s[:idx]
		}
		s = strings.TrimSpace(s)
	}

	if !strings.Contains(s, "\n") && strings.Contains(s, `\n`) {
		s = strings.ReplaceAll(s, `\n`, "\n")
		s = strings.ReplaceAll(s, `\"`, `"`)
		s = strings.ReplaceAll(s, `\\`, `\`)
	}

	// Strip all HTML comments — models ignore "no comments" instructions often enough
	// that we enforce it here instead.
	for {
		start := strings.Index(s, "<!--")
		if start == -1 {
			break
		}
		end := strings.Index(s[start:], "-->")
		if end == -1 {
			break
		}
		s = s[:start] + s[start+end+3:]
	}

	return s
}

// runOpenAI sends the prompt to gpt-4.1 and returns the generated HTML directly.
// If existingHTML is non-empty, the model is asked to review and improve the existing page (update mode).
func runOpenAI(ctx context.Context, htmlPrompt, existingHTML string) (string, error) {
	log.Printf("[openai] ========================================")
	if existingHTML != "" {
		log.Printf("[openai] update mode — existing HTML is %d bytes, will review and improve", len(existingHTML))
	} else {
		log.Printf("[openai] create mode — generating HTML from scratch")
	}
	log.Printf("[openai] prompt length: %d chars", len(htmlPrompt))
	log.Printf("[openai] prompt preview: %.200s...", htmlPrompt)
	log.Printf("[openai] ========================================")
	log.Printf("[openai] sending request to OpenAI...")

	client := openai.NewClient()

	const createSystemMsg = `You are an expert frontend developer. Output a complete, working HTML landing page and NOTHING ELSE.

ABSOLUTE RULES — breaking any of these makes the output unusable:
1. Your response MUST begin with <!DOCTYPE html> — the very first character must be <
2. ZERO HTML comments (<!-- -->) anywhere in the output — not a single one
3. ZERO markdown — no backtick fences, no asterisks, no preamble text
4. All CSS inside one <style> block, all JavaScript inside one <script> block before </body>
5. No external files, no CDN links, no imports — fully self-contained
6. No <a href> links that navigate away from the page
7. Form inputs MUST be real <input type="email">, <input type="text"> elements — never styled divs
8. COPY THE VARIABLES WL_URL AND WL_CID AND THE ENTIRE wlSubmit FUNCTION FROM THE SPEC INTO YOUR <script> BLOCK EXACTLY AS WRITTEN — do not rename, rewrite, or omit any part. Wire it to the form submit event exactly as the spec instructs.`

	const updateSystemMsg = `You are an expert frontend developer. You will receive an existing HTML page and an updated spec. Apply only what needs to change. Output the complete updated HTML and NOTHING ELSE.

ABSOLUTE RULES:
1. Response MUST begin with <!DOCTYPE html> — first character is <
2. ZERO HTML comments (<!-- -->) anywhere
3. ZERO markdown — no backtick fences, no preamble
4. Keep all existing functionality intact, especially the waiting list fetch() code`

	var systemMsg string
	var userMsg string
	if existingHTML != "" {
		systemMsg = updateSystemMsg
		userMsg = htmlPrompt + "\n\n---EXISTING_HTML---\n" + existingHTML
	} else {
		systemMsg = createSystemMsg
		userMsg = htmlPrompt
	}

	completion, err := client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: "gpt-4.1",
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(systemMsg),
			openai.UserMessage(userMsg),
		},
	})
	if err != nil {
		log.Printf("[openai] ERROR: request failed: %v", err)
		return "", fmt.Errorf("openai chat completion failed: %w", err)
	}
	if len(completion.Choices) == 0 {
		log.Printf("[openai] ERROR: no choices returned")
		return "", fmt.Errorf("openai returned no choices")
	}

	raw := completion.Choices[0].Message.Content
	log.Printf("[openai] response received (%d chars raw)", len(raw))
	log.Printf("[openai] usage: prompt_tokens=%d completion_tokens=%d total=%d",
		completion.Usage.PromptTokens, completion.Usage.CompletionTokens, completion.Usage.TotalTokens)
	log.Printf("[openai] finish reason: %s", completion.Choices[0].FinishReason)
	log.Printf("[openai] response preview: %.200s...", raw)

	html := SanitizeHTML(raw)
	log.Printf("[openai] sanitized HTML ready (%d bytes)", len(html))
	log.Printf("[openai] ========================================")
	return html, nil
}

// RunClaudeFromFile reads a prompt from the given file path and runs claude with it.
func RunClaudeFromFile(promptFilePath string) (string, error) {
	promptBytes, err := os.ReadFile(promptFilePath)
	if err != nil {
		return "", fmt.Errorf("read prompt file: %w", err)
	}
	return runClaude(string(promptBytes))
}

func runClaude(claudePrompt string) (string, error) {
	id := uuid.New().String()
	dir := filepath.Join(projectsDir(), id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", fmt.Errorf("failed to create project dir: %w", err)
	}

	cmd := exec.Command("claude", "--dangerously-skip-permissions", "-p", claudePrompt)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		log.Printf("[frontend-agent] claude output: %s", string(output))
		return "", fmt.Errorf("claude command failed: %w", err)
	}
	log.Printf("[frontend-agent] claude finished (%d bytes output)", len(output))

	indexPath := filepath.Join(dir, "index.html")
	htmlBytes, err := os.ReadFile(indexPath)
	if err != nil {
		return "", fmt.Errorf("failed to read index.html: %w", err)
	}
	html := SanitizeHTML(string(htmlBytes))
	log.Printf("[frontend-agent] index.html sanitized (%d bytes)", len(html))
	return html, nil
}

type frontendExecutor struct {
	promptAgent *agents.Agent
}

var _ a2asrv.AgentExecutor = (*frontendExecutor)(nil)

// waitingListAPIInstructions returns the mandatory API integration block.
// It contains actual JS code the model must copy verbatim — no inline comments
// so the model doesn't reproduce them in the output.
func waitingListAPIInstructions(companyID string) string {
	apiURL := config.APIBaseURL()
	return fmt.Sprintf(`

WAITING LIST FORM — MANDATORY:
The waiting list modal form must submit via JavaScript fetch using this exact code:

var WL_URL = "%s/public/waiting-list";
var WL_CID = %s;
function wlSubmit(emailVal, nameVal, msgVal, successEl, errorEl, formEl) {
  var body = {company_id: WL_CID, email: emailVal, source_url: window.location.href};
  if (nameVal) body.name = nameVal;
  if (msgVal) body.message = msgVal;
  fetch(WL_URL, {method: "POST", headers: {"Content-Type": "application/json"}, body: JSON.stringify(body)})
    .then(function(r) {
      if (r.ok) { formEl.style.display = "none"; successEl.style.display = "block"; }
      else { errorEl.textContent = "Something went wrong. Please try again."; errorEl.style.display = "block"; }
    })
    .catch(function() { errorEl.textContent = "Something went wrong. Please try again."; errorEl.style.display = "block"; });
}

Wire wlSubmit to the form's submit event handler. Pass the actual DOM elements for successEl, errorEl, formEl.
The form must have at minimum an email input (type="email", required) and a submit button.
Name and message inputs are encouraged but optional.
`, apiURL, companyID)
}

func (e *frontendExecutor) Execute(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	raw := reqCtx.Message.Parts[0].(a2a.TextPart).Text
	planID, companyID, designDoc, plan, existingHTML := parseMessage(raw)
	log.Printf("[frontend-agent] received message (plan_id=%q, company_id=%q, plan=%d chars, design_doc=%d chars, existing_html=%d bytes)", planID, companyID, len(plan), len(designDoc), len(existingHTML))

	if existingHTML != "" {
		log.Printf("[frontend-agent] mode=update (existing HTML: %d bytes)", len(existingHTML))
	} else {
		log.Printf("[frontend-agent] mode=create (no existing HTML)")
	}

	defer func() {
		if r := recover(); r != nil {
			log.Printf("[frontend-agent] panic: %v", r)
		}
	}()

	agentInput := plan
	if designDoc != "" {
		agentInput = fmt.Sprintf("---DESIGN_DOC---\n%s\n---PLAN---\n%s", designDoc, plan)
		log.Printf("[frontend-agent] injecting design doc into prompt agent input")
	}

	log.Printf("[frontend-agent] running prompt agent (gpt-4.1-mini) to derive HTML prompt...")
	result, err := agents.Run(ctx, e.promptAgent, agentInput)
	if err != nil {
		return fmt.Errorf("prompt agent failed: %w", err)
	}
	claudePrompt, ok := result.FinalOutput.(string)
	if !ok {
		return fmt.Errorf("unexpected output type %T", result.FinalOutput)
	}
	log.Printf("[frontend-agent] design spec ready (%d chars)", len(claudePrompt))

	// Wrap the design spec in a direct HTML generation prompt.
	// The prompt agent outputs design details; we own the implementation rules and API wiring.
	htmlPrompt := fmt.Sprintf(
		"Build a complete, production-quality single-page HTML landing page from this specification.\n\nPAGE SPECIFICATION:\n%s%s",
		claudePrompt,
		waitingListAPIInstructions(companyID),
	)
	log.Printf("[frontend-agent] full HTML prompt ready (%d chars, api=%s, company_id=%s)", len(htmlPrompt), config.APIBaseURL(), companyID)

	claudePrompt = htmlPrompt

	savePrompt(planID, claudePrompt)

	html, err := runOpenAI(ctx, claudePrompt, existingHTML)
	if err != nil {
		return err
	}

	html = injectWaitingListCode(html, companyID)

	response := a2a.NewMessage(a2a.MessageRoleAgent, a2a.TextPart{Text: html})
	return q.Write(ctx, response)
}

func (e *frontendExecutor) Cancel(ctx context.Context, reqCtx *a2asrv.RequestContext, q eventqueue.Queue) error {
	return nil
}

func StartFrontendAgent() {
	promptAgent := agents.
		New("Frontend Design Spec Writer").
		WithInstructions(`You are an expert frontend engineer and UI designer.
You receive a landing page plan and optionally a DESIGN_DOC section.

Your job is to produce a rich, detailed PAGE SPECIFICATION that will be given directly to an HTML code generator.

If a DESIGN_DOC section is present, extract exact colors, typography, component styles, and spacing from it.
Those values override anything in the plan.

Your specification must cover:
- Product name and one-sentence description
- Exact color palette: hex codes for primary, secondary, background, surface, text, accent
- Typography: font family choices with fallback stacks, size scale, weights
- Hero section: exact headline, subheadline, CTA button label and style
- Every page section in order with exact copy (all text, headings, feature names, descriptions)
- Visual treatment for each section (layout, background, imagery style, spacing feel)
- Waiting list section: what the CTA button says, what the modal title says
- Responsive behavior notes (how it collapses on mobile)
- Any animations or micro-interactions (scroll reveals, hover effects, transitions)

Output ONLY the specification — no preamble, no explanation, no markdown fences.`).
		WithModel("gpt-4.1")

	executor := &frontendExecutor{promptAgent: promptAgent}

	agentCard := &a2a.AgentCard{
		Name:               "Frontend Agent",
		Description:        "Converts a landing page plan into a production-ready index.html using Claude Code",
		URL:                fmt.Sprintf("http://127.0.0.1:%d/invoke", FrontendAgentPort),
		PreferredTransport: a2a.TransportProtocolJSONRPC,
		DefaultInputModes:  []string{"text"},
		DefaultOutputModes: []string{"text"},
		Capabilities:       a2a.AgentCapabilities{Streaming: true},
		Skills: []a2a.AgentSkill{
			{
				ID:          "build_landing_page",
				Name:        "Build Landing Page",
				Description: "Takes a landing page plan and returns the complete index.html content with a waiting list modal",
				Tags:        []string{"frontend", "landing page", "claude code"},
				Examples:    []string{"# Product Plan\n## Hero\n..."},
			},
		},
	}

	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", FrontendAgentPort))
	if err != nil {
		log.Fatalf("[frontend-agent] Failed to bind to port: %v", err)
	}
	log.Printf("[frontend-agent] Starting on 127.0.0.1:%d", FrontendAgentPort)

	requestHandler := a2asrv.NewHandler(executor, a2asrv.WithExtendedAgentCard(agentCard))

	mux := http.NewServeMux()
	mux.Handle("/invoke", a2asrv.NewJSONRPCHandler(requestHandler))
	mux.Handle(a2asrv.WellKnownAgentCardPath, a2asrv.NewStaticAgentCardHandler(agentCard))

	if err := http.Serve(listener, mux); err != nil {
		log.Printf("[frontend-agent] Server stopped: %v", err)
	}
}
