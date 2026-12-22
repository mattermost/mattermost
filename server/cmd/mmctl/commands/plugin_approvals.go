// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

package commands

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/v8/channels/app"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/client"
	"github.com/mattermost/mattermost/server/v8/cmd/mmctl/printer"
)

var PluginApprovalsCmd = &cobra.Command{
	Use:   "approvals",
	Short: "Manage permission approvals of Plugin v2 plugins",
}

var PluginApprovalsListCmd = &cobra.Command{
	Use:     "list",
	Short:   "List permission approvals",
	Long:    "List the permissions each plugin asks for, the plugin author's reasons, the risk tier and whether an admin approved them.",
	Example: `  plugin approvals list`,
	Args:    cobra.NoArgs,
	RunE:    withClient(pluginApprovalsListCmdF),
}

var PluginApprovalsApproveCmd = &cobra.Command{
	Use:   "approve [plugin-id]",
	Short: "Approve the permissions of a plugin",
	Long:  "Approve the permissions of a plugin. The hash and the review digest, both shown by \"plugin approvals list\", identify exactly what you reviewed. A Privileged plugin gets full access to the server's data, so repeat its ID in --confirm-plugin-id.",
	Example: `  plugin approvals approve com.example.plugin --hash 188a81ba... --review-digest 5f0c2e91...
  plugin approvals approve com.example.plugin --hash 188a81ba... --review-digest 5f0c2e91... --confirm-plugin-id com.example.plugin`,
	Args:              cobra.ExactArgs(1),
	RunE:              withClient(pluginApprovalsApproveCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

var PluginApprovalsRevokeCmd = &cobra.Command{
	Use:   "revoke [plugin-id]",
	Short: "Revoke the approvals of a plugin",
	Long:  "Revoke all approvals of a plugin, or only the one for the given hash. A running plugin that is no longer approved is stopped.",
	Example: `  plugin approvals revoke com.example.plugin
  plugin approvals revoke com.example.plugin --hash 188a81ba...`,
	Args:              cobra.ExactArgs(1),
	RunE:              withClient(pluginApprovalsRevokeCmdF),
	ValidArgsFunction: validateArgsWithClient(pluginIDCompletionF),
}

var PluginManifestHashCmd = &cobra.Command{
	Use:   "manifest-hash [path]",
	Short: "Print the permissions hash of a plugin manifest",
	Long:  "Print the hash of the permissions in a manifest. The path is a manifest file or the directory that contains it. No server is needed.",
	Example: `  plugin manifest-hash ./plugin.json
  plugin manifest-hash ./my-plugin`,
	Args: cobra.ExactArgs(1),
	RunE: pluginManifestHashCmdF,
}

func init() {
	PluginApprovalsApproveCmd.Flags().String("hash", "", "Hash of the permissions to approve")
	_ = PluginApprovalsApproveCmd.MarkFlagRequired("hash")
	PluginApprovalsApproveCmd.Flags().String("review-digest", "", "Review digest of the version you reviewed")
	_ = PluginApprovalsApproveCmd.MarkFlagRequired("review-digest")
	PluginApprovalsApproveCmd.Flags().String("confirm-plugin-id", "", "ID of the plugin, to confirm that a Privileged plugin gets full access to the server's data. A plugin with the permission legacy_full also gets the whole configuration, including the database password, the S3 keys and all other secrets")
	PluginApprovalsRevokeCmd.Flags().String("hash", "", "Revoke only the approval for this permissions hash")

	PluginApprovalsCmd.AddCommand(
		PluginApprovalsListCmd,
		PluginApprovalsApproveCmd,
		PluginApprovalsRevokeCmd,
	)
	PluginCmd.AddCommand(
		PluginApprovalsCmd,
		PluginManifestHashCmd,
	)
}

func pluginApprovalsListCmdF(c client.Client, cmd *cobra.Command, _ []string) error {
	approvals, _, err := c.GetPluginV2Approvals(context.TODO())
	if err != nil {
		return fmt.Errorf("unable to list plugin approvals: %w", err)
	}
	if isJSONOutput(cmd) {
		printer.Print(approvals)
		return nil
	}
	if len(approvals) == 0 {
		printer.Print("No plugins found")
		return nil
	}
	for _, a := range approvals {
		var sb strings.Builder
		fmt.Fprintf(&sb, "%s: version=%s state=%s allowed=%t tier=%s hash=%s review_digest=%s",
			a.PluginID, a.Version, a.State, a.Allowed, a.RiskTier, a.PermissionsSHA256, a.ReviewDigest)
		if a.BlockedReason != "" {
			sb.WriteString(" blocked_reason=" + a.BlockedReason)
		}
		for _, p := range a.Permissions {
			fmt.Fprintf(&sb, "\n  %s: tier=%s", p.Key, p.Tier)
			if len(p.Values) > 0 {
				fmt.Fprintf(&sb, " values=[%s]", strings.Join(p.Values, ","))
			}
			if p.Justification != "" {
				fmt.Fprintf(&sb, " reason=%q", p.Justification)
			}
		}
		printer.Print(sb.String())
	}
	return nil
}

func pluginApprovalsApproveCmdF(c client.Client, cmd *cobra.Command, args []string) error {
	hash, _ := cmd.Flags().GetString("hash")
	digest, _ := cmd.Flags().GetString("review-digest")
	confirmID, _ := cmd.Flags().GetString("confirm-plugin-id")
	hash, digest = strings.TrimSpace(hash), strings.TrimSpace(digest)
	if hash == "" || digest == "" {
		return errors.New("the hash and the review digest of the permissions to approve are required")
	}

	status, _, err := c.ApprovePluginV2Permissions(context.TODO(), args[0], &model.PluginV2ApproveRequest{
		PermissionsSHA256: hash,
		ReviewDigest:      digest,
		ConfirmPluginID:   confirmID,
	})
	if err != nil {
		return fmt.Errorf("unable to approve plugin %s: %w", args[0], err)
	}
	if isJSONOutput(cmd) {
		printer.Print(status)
		return nil
	}
	printer.Print(fmt.Sprintf("Approved permissions %s for plugin: %s", status.PermissionsSHA256, status.PluginID))
	return nil
}

func pluginApprovalsRevokeCmdF(c client.Client, cmd *cobra.Command, args []string) error {
	hash, _ := cmd.Flags().GetString("hash")
	hash = strings.TrimSpace(hash)
	if cmd.Flags().Changed("hash") && hash == "" {
		return errors.New("the hash is empty; leave out --hash to revoke all approvals")
	}
	if _, err := c.RevokePluginV2Permissions(context.TODO(), args[0], hash); err != nil {
		return fmt.Errorf("unable to revoke the approval of plugin %s: %w", args[0], err)
	}
	printer.Print("Revoked approval for plugin: " + args[0])
	return nil
}

func pluginManifestHashCmdF(_ *cobra.Command, args []string) error {
	path := filepath.Clean(args[0])
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	dir := path
	if !info.IsDir() {
		dir = filepath.Dir(path)
	}
	manifest, found, err := model.FindManifest(dir)
	if err != nil {
		return fmt.Errorf("unable to read the plugin manifest: %w", err)
	}
	if !info.IsDir() && filepath.Base(found) != filepath.Base(path) {
		return fmt.Errorf("%s is not a plugin manifest", path)
	}
	printer.Print(app.ManifestPermissionsFromModel(manifest).PermissionsSHA256())
	return nil
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
