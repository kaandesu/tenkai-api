package deploy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type deleteClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newDeleteClient(baseURL, token string) *deleteClient {
	return &deleteClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{},
	}
}

func (c *deleteClient) deleteApp(appUUID string) error {
	req, err := http.NewRequest(http.MethodDelete,
		c.baseURL+"/api/v1/applications/"+appUUID+"?delete_configurations=true&delete_volumes=true&docker_cleanup=true",
		nil,
	)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("delete application: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}

type cancelClient struct {
	baseURL string
	token   string
	http    *http.Client
}

func newCancelClient(baseURL, token string) *cancelClient {
	return &cancelClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{},
	}
}

// getLatestDeploymentUUID returns the most recent deployment UUID for a Coolify app.
func (c *cancelClient) getLatestDeploymentUUID(appUUID string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, c.baseURL+"/api/v1/deployments/applications/"+appUUID+"?take=1", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("list deployments: %w", err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("list deployments: status %d: %s", resp.StatusCode, string(body))
	}

	var results []struct {
		DeploymentUUID string `json:"deployment_uuid"`
	}
	if err := json.Unmarshal(body, &results); err != nil {
		return "", fmt.Errorf("decode deployments: %w", err)
	}
	if len(results) == 0 {
		return "", nil
	}
	return results[0].DeploymentUUID, nil
}

// cancelDeployment calls the Coolify cancel endpoint for a specific deployment UUID.
func (c *cancelClient) cancelDeployment(deploymentUUID string) error {
	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/api/v1/deployments/"+deploymentUUID+"/cancel", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("cancel deployment: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("cancel deployment: status %d: %s", resp.StatusCode, string(body))
	}
	return nil
}
