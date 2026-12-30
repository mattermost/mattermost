package common

import (
	"net/url"

	"github.com/mattermost/mattermost/server/public/pluginapi"
)

// GetPluginURL returns a url like siteURL/plugins/pluginID based on the information from the client.
// If any error happens in the process, a empty string is returned.
func GetPluginURL(client *pluginapi.Client) string {
	mattermostSiteURL := client.Configuration.GetConfig().ServiceSettings.SiteURL
	if mattermostSiteURL == nil {
		return ""
	}
	siteURL, err := url.Parse(*mattermostSiteURL)
	if err != nil {
		return ""
	}
	manifest, err := client.System.GetManifest()
	if err != nil {
		return ""
	}

	// Root an empty path so that an unset site URL still yields "/plugins/<id>".
	if siteURL.Path == "" {
		siteURL.Path = "/"
	}
	return siteURL.JoinPath("plugins", manifest.Id).String()
}
