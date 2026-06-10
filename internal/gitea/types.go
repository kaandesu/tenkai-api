package gitea

type IssueCreate struct {
	Title  string  `json:"title"`
	Body   string  `json:"body"`
	Labels []int64 `json:"labels,omitempty"`
}

type Issue struct {
	ID     int64   `json:"number"`
	Title  string  `json:"title"`
	Body   string  `json:"body"`
	State  string  `json:"state"`
	Labels []Label `json:"labels"`
}

type Label struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Comment struct {
	ID   int64  `json:"id"`
	Body string `json:"body"`
	User struct {
		Login string `json:"login"`
	} `json:"user"`
}

type fileContent struct {
	Content string `json:"content"`
	SHA     string `json:"sha"`
}

type createFileReq struct {
	Message string `json:"message"`
	Content string `json:"content"`
	Branch  string `json:"branch,omitempty"`
}

type updateFileReq struct {
	Message string `json:"message"`
	Content string `json:"content"`
	SHA     string `json:"sha"`
	Branch  string `json:"branch,omitempty"`
}

type forkReq struct {
	Organization string `json:"organization"`
}

type generateRepoReq struct {
	Owner      string `json:"owner"`
	Name       string `json:"name"`
	Private    bool   `json:"private"`
	GitContent bool   `json:"git_content"`
}

type createLabelReq struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type addLabelReq struct {
	Labels []int64 `json:"labels"`
}

type createCommentReq struct {
	Body string `json:"body"`
}

type createIssueResp struct {
	Number int64 `json:"number"`
}

type repoInfo struct {
	CloneURL      string `json:"clone_url"`
	DefaultBranch string `json:"default_branch"`
}

// migrateRepoReq mirrors Gitea POST /api/v1/repos/migrate.
type migrateRepoReq struct {
	CloneAddr    string `json:"clone_addr"`
	RepoOwner    string `json:"repo_owner"`
	RepoName     string `json:"repo_name"`
	Mirror       bool   `json:"mirror"`
	Private      bool   `json:"private"`
	Description  string `json:"description,omitempty"`
	Service      string `json:"service,omitempty"`       // "git" for a generic public URL
	AuthUsername string `json:"auth_username,omitempty"` // "x-access-token" for a GitHub App token
	AuthPassword string `json:"auth_password,omitempty"` // installation token (private repos)
}
