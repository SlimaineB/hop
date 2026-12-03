package plugins

// Info describes a built-in source for `hop config sources`.
type Info struct {
	ID          string
	Title       string
	Kind        string
	Description string
	Selectors   []string
}

func Catalog() []Info {
	return []Info{
		{ID: "pods", Title: "Pods", Kind: "pods", Description: "Kubernetes pods from every kubeconfig context"},
		{ID: "servers", Title: "VMs", Kind: "servers", Description: "SSH, configured and live cloud VM/server inventory", Selectors: []string{"vm", "vms"}},
		{ID: "containers", Title: "Containers", Kind: "containers", Description: "Docker and Podman containers", Selectors: []string{"container", "containers", "ctr", "docker", "podman"}},
		{ID: "files", Title: "Files", Kind: "files", Description: "Local, SSH and S3 files; list, copy and serve over HTTP", Selectors: []string{"file", "files", "fs"}},
		{ID: "s3", Title: "S3", Kind: "s3", Description: "S3 buckets and objects through the AWS SDK", Selectors: []string{"s3", "bucket", "buckets"}},
		{ID: "repos", Title: "Repositories", Kind: "repos", Description: "Local Git repositories with GitHub/GitLab/Bitbucket links and remote search", Selectors: []string{"git", "repos"}},
		{ID: "packages", Title: "Images", Kind: "packages", Description: "Container images and tags from GHCR, GitLab, and registries", Selectors: []string{"pkg", "packages", "registry"}},
		{ID: "deps", Title: "Packages", Kind: "deps", Description: "Python, npm, Maven and Gradle dependencies in local projects", Selectors: []string{"dep", "deps", "dependency", "dependencies", "pip", "python", "npm", "maven", "gradle", "java"}},
		{ID: "tickets", Title: "Tickets", Kind: "tickets", Description: "Issue tracker tickets (network, opt-in per search)", Selectors: []string{"ticket", "tickets", "issue", "issues"}},
		{ID: "shortcuts", Title: "Shortcuts", Kind: "shortcuts", Description: "Browser shortcuts from the hop config", Selectors: []string{"link", "links", "shortcut", "shortcuts"}},
	}
}
