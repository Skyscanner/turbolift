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
	"bytes"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/skyscanner/turbolift/internal/github"
	"github.com/skyscanner/turbolift/internal/testsupport"
)

func TestItRequiresProjectOwner(t *testing.T) {
	gh = github.NewAlwaysSucceedsFakeGitHub()
	testsupport.PrepareTempCampaign(true, "org/repo1")

	_, err := runCommand()
	assert.Error(t, err)
}

func TestItAddsPrsToProject(t *testing.T) {
	fakeGitHub := github.NewFakeGitHub(func(command github.Command, args []string) (bool, error) {
		return true, nil
	}, func(workingDir string) (interface{}, error) {
		return &github.PrStatus{Url: "https://github.com/" + workingDir + "/pull/1"}, nil
	})
	gh = fakeGitHub
	testsupport.PrepareTempCampaign(true, "org/repo1", "org/repo2")

	out, err := runCommand("--project-owner", "org", "--project-title", "My project")
	assert.NoError(t, err)
	assert.Contains(t, out, "turbolift create-project completed")
	assert.Contains(t, out, "2 OK, 0 skipped")

	fakeGitHub.AssertCalledWith(t, [][]string{
		{"ensure_project", "org", "My project"},
		{"get_pr", "work/org/repo1"},
		{"add_pr_to_project", "org", "1", "https://github.com/work/org/repo1/pull/1"},
		{"get_pr", "work/org/repo2"},
		{"add_pr_to_project", "org", "1", "https://github.com/work/org/repo2/pull/1"},
	})
}

func TestItSkipsReposWithoutPr(t *testing.T) {
	fakeGitHub := github.NewFakeGitHub(func(command github.Command, args []string) (bool, error) {
		return true, nil
	}, func(workingDir string) (interface{}, error) {
		return nil, &github.NoPRFoundError{Path: workingDir}
	})
	gh = fakeGitHub
	testsupport.PrepareTempCampaign(true, "org/repo1")

	out, err := runCommand("--project-owner", "org")
	assert.NoError(t, err)
	assert.Contains(t, out, "0 OK, 1 skipped")
}

func TestItReportsNonMissingPrLookupErrorsAsFailures(t *testing.T) {
	fakeGitHub := github.NewFakeGitHub(func(command github.Command, args []string) (bool, error) {
		return true, nil
	}, func(workingDir string) (interface{}, error) {
		return nil, errors.New("authentication failed")
	})
	gh = fakeGitHub
	testsupport.PrepareTempCampaign(true, "org/repo1")

	out, err := runCommand("--project-owner", "org")
	assert.NoError(t, err)
	assert.Contains(t, out, "0 OK, 0 skipped, 1 errored")
}

func TestItStopsIfProjectCannotBeCreated(t *testing.T) {
	fakeGitHub := github.NewAlwaysFailsFakeGitHub()
	gh = fakeGitHub
	testsupport.PrepareTempCampaign(true, "org/repo1")

	_, err := runCommand("--project-owner", "org")
	assert.NoError(t, err)
	fakeGitHub.AssertCalledWith(t, [][]string{
		{"ensure_project", "org", testsupport.Pwd()},
	})
}

func runCommand(args ...string) (string, error) {
	cmd := NewCreateProjectCmd()
	cmd.SetArgs(args)
	outBuffer := bytes.NewBufferString("")
	cmd.SetOut(outBuffer)
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	err := cmd.Execute()
	return outBuffer.String(), err
}
