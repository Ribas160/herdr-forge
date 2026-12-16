package demo

import (
	"fmt"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const wishlistAsset = "7a1e4c2b-3d5f-4a6b-9c8d-0e1f2a3b4c5d"

func githubPRURL(repo string, number int) string {
	return fmt.Sprintf("https://%s/%s/pull/%d", GitHubHost, repo, number)
}

func githubJobURL(repo string, run, id int) string {
	return fmt.Sprintf("https://%s/%s/actions/runs/%d/job/%d", GitHubHost, repo, run, id)
}

func githubPictures() map[string][]byte {
	return map[string][]byte{wishlistAsset: wishlistPicture(), shareDialogFile: wishlistPicture()}
}

func githubDetails(now time.Time) []forge.Detail {
	return []forge.Detail{
		wishlistPR(now),
		basketLoginPR(now),
		categoryCachePR(now),
		creditNotesPR(now),
		pdfInvoicesPR(now),
		dunningPR(now),
		terraformPR(now),
		emptyBasketPR(now),
		searchSynonymsPR(now),
		oldCheckoutPR(now),
	}
}

func githubPR(now time.Time, repo string, number int, title string, updated, opened time.Duration) forge.Detail {
	return forge.Detail{
		ChangeRequest: forge.ChangeRequest{
			Ref:          forge.Ref{Repo: repo, Number: number},
			Title:        title,
			URL:          githubPRURL(repo, number),
			State:        forge.StateOpen,
			TargetBranch: "main",
			CreatedAt:    now.Add(-opened),
			UpdatedAt:    now.Add(-updated),
		},
		Commits: 2,
	}
}

func githubChecks(now time.Time, repo string, run int, sha, by string, started time.Duration, tests forge.PipelineStatus) *forge.Pipeline {
	stages := []forge.Stage{
		stage("CI",
			job("lint", forge.PipelinePassed, 41*time.Second, githubJobURL(repo, run, run*10+1)),
			job("test (ubuntu-latest)", tests, 154*time.Second, githubJobURL(repo, run, run*10+2)),
			job("test (macos-latest)", forge.PipelinePassed, 201*time.Second, githubJobURL(repo, run, run*10+3)),
			job("build", forge.PipelinePassed, 73*time.Second, githubJobURL(repo, run, run*10+4))),
		stage("CodeQL",
			job("analyze (javascript)", forge.PipelinePassed, 96*time.Second, githubJobURL(repo, run+1, run*10+5))),
		stage("statuses",
			job("deploy/preview", forge.PipelinePassed, 0, "https://"+GitHubHost+"/"+repo+"/deployments")),
	}

	return &forge.Pipeline{Status: pipelineStatus(stages), SHA: sha, CreatedAt: now.Add(-started), User: user(by), Stages: stages}
}

func wishlistPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/shop", 214, "feat: share wishlists by link (SHOP-1240)", 50*time.Minute, 4*time.Hour)
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("bob", forge.ReviewApproved), reviewer("carol", forge.ReviewReviewed)}
	d.SourceBranch = "feature/SHOP-1240-share-wishlist"
	d.Merge, d.PipelineStatus = forge.MergeReady, forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 1
	d.Comments, d.ThreadsResolved, d.ThreadsResolvable = 4, 2, 2
	d.Additions, d.Deletions, d.Files = 310, 24, 11
	d.Labels = []string{"feature", "wishlist"}
	d.Description = "## What\n\nA wishlist can be shared with a read-only link (SHOP-1240).\n\n" +
		"![Share dialog](https://" + GitHubHost + "/user-attachments/assets/" + wishlistAsset + ")\n\n" +
		"## Notes\n\n- links expire after 30 days\n- the owner can revoke a link at any time\n"
	d.Threads = []forge.Thread{
		{Resolvable: true, Resolved: true, File: "app/wishlist/share.ts", Line: 18, URL: d.URL + "#discussion_r3101", Notes: []forge.Note{
			note("bob", now.Add(-3*time.Hour), "Should the token be longer than 16 bytes?"),
			note("alice", now.Add(-150*time.Minute), "Made it 32."),
		}},
		{URL: d.URL + "#issuecomment-3102", Notes: []forge.Note{
			note("carol", now.Add(-60*time.Minute), "Tried it on the preview, works nicely on mobile too."),
		}},
	}
	d.Pipeline = githubChecks(now, "acme/shop", 9104, "3c5a7e1", "alice", time.Hour, forge.PipelinePassed)

	return d
}

func basketLoginPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/shop", 209, "fix: keep the basket after login (SHOP-1236)", 2*time.Hour, 46*time.Hour)
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("carol", forge.ReviewChangesRequested)}
	d.SourceBranch = "fix/SHOP-1236-basket-login"
	d.Merge, d.PipelineStatus = forge.MergeApproval, forge.PipelineFailed
	d.ApprovalsRequired = 1
	d.Comments, d.ThreadsResolved, d.ThreadsResolvable = 5, 1, 3
	d.Additions, d.Deletions, d.Files = 64, 20, 4
	d.Description = "Merges the guest basket into the customer's basket on login instead of dropping it (SHOP-1236).\n"
	d.Threads = []forge.Thread{
		{Resolvable: true, File: "app/basket/merge.ts", Line: 42, URL: d.URL + "#discussion_r3201", Notes: []forge.Note{
			note("carol", now.Add(-3*time.Hour), "Quantities should add up, not replace each other."),
		}},
		{URL: d.URL + "#pullrequestreview-3202", Notes: []forge.Note{
			note("carol", now.Add(-3*time.Hour), "Two cases are missing, see the comments."),
		}},
	}
	d.Pipeline = githubChecks(now, "acme/shop", 9098, "b2d4f60", "alice", 2*time.Hour, forge.PipelineFailed)

	return d
}

func categoryCachePR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/shop", 205, "perf: cache the category tree", 3*time.Hour, 8*time.Hour)
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("bob", forge.ReviewApproved)}
	d.SourceBranch = "perf/category-cache"
	d.Merge, d.PipelineStatus = forge.MergeReady, forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 1
	d.Comments = 2
	d.Additions, d.Deletions, d.Files = 58, 11, 3
	d.Description = "Caches the category tree for five minutes; the menu no longer queries it on every page.\n"
	d.Pipeline = githubChecks(now, "acme/shop", 9090, "c47e1b2", "alice", 3*time.Hour, forge.PipelinePassed)

	return d
}

func creditNotesPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/billing", 60, "fix: credit notes keep the original tax rate (BILL-358)", 5*time.Hour, 7*time.Hour)
	d.Author, d.Assignees = user("carol"), users("alice", "carol")
	d.Reviewers = []forge.Reviewer{reviewer("alice", forge.ReviewPending)}
	d.SourceBranch = "fix/BILL-358-credit-note-tax"
	d.Merge, d.PipelineStatus = forge.MergeApproval, forge.PipelineFailed
	d.ApprovalsRequired = 1
	d.Comments = 1
	d.Additions, d.Deletions, d.Files = 33, 7, 2
	d.Description = "A credit note now copies the tax rate of its invoice instead of using today's (BILL-358).\n"
	d.Pipeline = githubChecks(now, "acme/billing", 4415, "9a0d5c3", "carol", 5*time.Hour, forge.PipelineFailed)

	return d
}

func pdfInvoicesPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/billing", 57, "feat: PDF invoices in the customer's language (BILL-361)", 4*time.Hour, 100*time.Hour)
	d.State, d.Merge = forge.StateDraft, forge.MergeDraft
	d.Author, d.Assignees = user("alice"), users("alice")
	d.SourceBranch = "feature/BILL-361-pdf-locale"
	d.PipelineStatus = forge.PipelineRunning
	d.Comments = 1
	d.Additions, d.Deletions, d.Files = 205, 31, 8
	d.Description = "Picks the invoice template by the customer's language (BILL-361).\n"
	d.Pipeline = githubChecks(now, "acme/billing", 4410, "91e0c3d", "alice", 5*time.Minute, forge.PipelineRunning)

	return d
}

func dunningPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/billing", 55, "refactor: move dunning levels to config", 6*time.Hour, 170*time.Hour)
	d.Author, d.Assignees = user("bob"), users("bob")
	d.Reviewers = []forge.Reviewer{reviewer("alice", forge.ReviewPending)}
	d.SourceBranch = "refactor/dunning-config"
	d.Merge, d.PipelineStatus = forge.MergeApproval, forge.PipelinePassed
	d.ApprovalsRequired = 1
	d.Comments = 2
	d.Additions, d.Deletions, d.Files = 88, 112, 6
	d.Description = "The dunning levels come from `config/dunning.yaml` instead of constants.\n"
	d.Pipeline = githubChecks(now, "acme/billing", 4402, "d4a8b19", "bob", 6*time.Hour, forge.PipelinePassed)

	return d
}

func terraformPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/infra", 31, "chore: pin terraform to 1.10", 9*time.Hour, 10*time.Hour)
	d.Author, d.Assignees = user("dave"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("alice", forge.ReviewApproved)}
	d.SourceBranch = "chore/terraform-1.10"
	d.Merge, d.NeedsRebase, d.Diverged = forge.MergeRebase, true, true
	d.PipelineStatus = forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 1
	d.Additions, d.Deletions, d.Files = 6, 6, 2
	d.Description = "Pins the Terraform version in CI and the dev container.\n"
	d.Pipeline = githubChecks(now, "acme/infra", 702, "f19c2b7", "dave", 9*time.Hour, forge.PipelinePassed)

	return d
}

func emptyBasketPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/shop-ios", 12, "fix: crash when the basket is empty (SHOP-1251)", 11*time.Hour, 30*time.Hour)
	d.Author, d.Assignees = user("carol"), users("carol")
	d.Reviewers = []forge.Reviewer{reviewer("alice", forge.ReviewPending), reviewer("bob", forge.ReviewApproved)}
	d.SourceBranch = "fix/SHOP-1251-empty-basket"
	d.HasConflicts, d.Merge = true, forge.MergeConflicts
	d.PipelineStatus = forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 2
	d.Comments = 3
	d.Additions, d.Deletions, d.Files = 19, 4, 2
	d.Description = "Guards the totals view against an empty basket (SHOP-1251).\n"
	d.Pipeline = githubChecks(now, "acme/shop-ios", 515, "08d1e5a", "carol", 11*time.Hour, forge.PipelinePassed)

	return d
}

func searchSynonymsPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/shop", 201, "feat: search synonyms (SHOP-1190)", 28*time.Hour, 75*time.Hour)
	d.State, d.Merge = forge.StateMerged, forge.MergeMerged
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("bob", forge.ReviewApproved)}
	d.SourceBranch = "feature/SHOP-1190-synonyms"
	d.PipelineStatus = forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 1
	d.Comments = 2
	d.Additions, d.Deletions, d.Files = 140, 10, 5
	d.Description = "\"sneakers\" finds trainers too (SHOP-1190).\n"
	d.Pipeline = githubChecks(now, "acme/shop", 9010, "5e2b0c8", "alice", 29*time.Hour, forge.PipelinePassed)

	return d
}

func oldCheckoutPR(now time.Time) forge.Detail {
	d := githubPR(now, "acme/shop", 198, "feat: one-page checkout", 70*time.Hour, 240*time.Hour)
	d.State, d.Merge = forge.StateClosed, forge.MergeClosed
	d.Author, d.Assignees = user("bob"), users("alice")
	d.SourceBranch = "feature/one-page-checkout"
	d.PipelineStatus = forge.PipelineFailed
	d.Comments = 6
	d.Additions, d.Deletions, d.Files = 820, 310, 24
	d.Description = "Replaced by the checkout steps work.\n"

	return d
}
