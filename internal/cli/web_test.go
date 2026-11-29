package cli

import "testing"

func TestCockpitViewURL(t *testing.T) {
	tests := []struct {
		name   string
		view   string
		target string
		want   string
	}{
		{
			name:   "server",
			view:   "servers",
			target: "/server?name=lab-ssh",
			want:   "http://127.0.0.1:1234/#view=servers&href=%2Fserver%3Fname%3Dlab-ssh",
		},
		{
			name:   "pod",
			view:   "kubernetes",
			target: "/pod?context=prod-eu&namespace=apps&name=api-123&q=12h",
			want:   "http://127.0.0.1:1234/#view=kubernetes&href=%2Fpod%3Fcontext%3Dprod-eu%26namespace%3Dapps%26name%3Dapi-123%26q%3D12h",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := cockpitViewURL("http://127.0.0.1:1234", test.view, test.target); got != test.want {
				t.Fatalf("cockpitViewURL() = %q, want %q", got, test.want)
			}
		})
	}
}
