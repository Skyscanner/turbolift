/*
 * Copyright 2021 Skyscanner Limited.
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 * https://www.apache.org/licenses/LICENSE-2.0
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 *
 */

package create_project

import (
	"errors"
	"os"
	"path"

	"github.com/spf13/cobra"

	"github.com/skyscanner/turbolift/internal/campaign"
	"github.com/skyscanner/turbolift/internal/colors"
	"github.com/skyscanner/turbolift/internal/github"
	"github.com/skyscanner/turbolift/internal/logging"
)

var gh github.GitHub = github.NewRealGitHub()

var (
	repoFile     string
	projectOwner string
	projectTitle string
)

func NewCreateProjectCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "create-project",
		Short: "Create (or reuse) a GitHub project and add the campaign's PRs to it",
		Long: `Finds a GitHub project with the given title, creating it if needed, and adds the PR of every repository in the campaign to it.
Requires the GitHub CLI to have the 'project' scope (gh auth refresh -s project).`,
		Run: run,
	}

	cmd.Flags().StringVar(&repoFile, "repos", "repos.txt", "A file containing a list of repositories to clone.")
	cmd.Flags().StringVar(&projectOwner, "project-owner", "", "Organisation or user that owns the GitHub project.")
	cmd.Flags().StringVar(&projectTitle, "project-title", "", "Title of the GitHub project to create or reuse (defaults to the campaign name).")
	_ = cmd.MarkFlagRequired("project-owner")

	return cmd
}

func run(c *cobra.Command, _ []string) {
	logger := logging.NewLogger(c)

	readCampaignActivity := logger.StartActivity("Reading campaign data (%s)", repoFile)
	options := campaign.NewCampaignOptions()
	options.RepoFilename = repoFile
	dir, err := campaign.OpenCampaign(options)
	if err != nil {
		readCampaignActivity.EndWithFailure(err)
		return
	}
	readCampaignActivity.EndWithSuccess()

	title := projectTitle
	if title == "" {
		title = dir.Name
	}
	projectActivity := logger.StartActivity("Finding or creating project %q for %s", title, projectOwner)
	project, err := gh.EnsureProject(projectActivity.Writer(), projectOwner, title)
	if err != nil {
		projectActivity.EndWithFailure(err)
		return
	}
	projectActivity.EndWithSuccess()
	logger.Successf("Tracking PRs in project %s\n", project.URL)

	doneCount := 0
	skippedCount := 0
	errorCount := 0
	for _, repo := range dir.Repos {
		repoDirPath := path.Join("work", repo.OrgName, repo.RepoName) // i.e. work/org/repo

		addActivity := logger.StartActivity("Adding PR in %s to project", repo.FullRepoName)

		if _, err = os.Stat(repoDirPath); os.IsNotExist(err) {
			addActivity.EndWithWarningf("Directory %s does not exist - has it been cloned?", repoDirPath)
			skippedCount++
			continue
		}

		pr, err := gh.GetPR(addActivity.Writer(), repoDirPath, dir.Name)
		if err != nil {
			var noPR *github.NoPRFoundError
			if errors.As(err, &noPR) {
				addActivity.EndWithWarningf("No PR found: %v", err)
				skippedCount++
			} else {
				addActivity.EndWithFailure(err)
				errorCount++
			}
			continue
		}

		if err := gh.AddPRToProject(addActivity.Writer(), projectOwner, project.Number, pr.Url); err != nil {
			addActivity.EndWithFailure(err)
			errorCount++
			continue
		}
		addActivity.EndWithSuccess()
		doneCount++
	}

	if errorCount == 0 {
		logger.Successf("turbolift create-project completed %s(%s, %s)\n", colors.Normal(), colors.Green(doneCount, " OK"), colors.Yellow(skippedCount, " skipped"))
	} else {
		logger.Warnf("turbolift create-project completed with %s %s(%s, %s, %s)\n", colors.Red("errors"), colors.Normal(), colors.Green(doneCount, " OK"), colors.Yellow(skippedCount, " skipped"), colors.Red(errorCount, " errored"))
	}
}
