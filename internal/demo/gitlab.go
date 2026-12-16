package demo

import (
	"fmt"
	"time"

	"github.com/Ribas160/herdr-forge/internal/forge"
)

const (
	checkoutUpload = "0f3c9a5e1b7d4c2a8e6f1a3b5c7d9e0f"
	checkoutFile   = "checkout-totals.png"
)

func gitlabMRURL(repo string, number int) string {
	return fmt.Sprintf("https://%s/%s/-/merge_requests/%d", GitLabHost, repo, number)
}

func gitlabJobURL(repo string, id int) string {
	return fmt.Sprintf("https://%s/%s/-/jobs/%d", GitLabHost, repo, id)
}

func gitlabPictures() map[string][]byte {
	return map[string][]byte{checkoutFile: checkoutPicture(), bannerFile: bannerPicture()}
}

func gitlabDetails(now time.Time) []forge.Detail {
	return []forge.Detail{
		promoTotalsMR(now),
		stockFilterMR(now),
		couponTestsMR(now),
		webhookRetryMR(now),
		checkoutStepsMR(now),
		invoiceRemindersMR(now),
		phpBumpMR(now),
		priceFormatterMR(now),
		vatRoundingMR(now),
		refundDocsMR(now),
		orderFiltersMR(now),
		csvExportMR(now),
	}
}

func gitlabMR(now time.Time, repo string, number int, title string, updated, opened time.Duration) forge.Detail {
	return forge.Detail{
		ChangeRequest: forge.ChangeRequest{
			Ref:          forge.Ref{Repo: repo, Number: number},
			Title:        title,
			URL:          gitlabMRURL(repo, number),
			State:        forge.StateOpen,
			TargetBranch: "main",
			CreatedAt:    now.Add(-opened),
			UpdatedAt:    now.Add(-updated),
		},
		Commits: 3,
	}
}

func gitlabPipeline(now time.Time, id int, sha string, by string, started time.Duration, stages ...forge.Stage) *forge.Pipeline {
	var total time.Duration

	for _, s := range stages {
		for _, j := range s.Jobs {
			total += j.Duration
		}
	}

	return &forge.Pipeline{
		ID:        fmt.Sprint(id),
		Status:    pipelineStatus(stages),
		Duration:  total,
		SHA:       sha,
		CreatedAt: now.Add(-started),
		User:      user(by),
		Stages:    stages,
	}
}

func pipelineStatus(stages []forge.Stage) forge.PipelineStatus {
	var jobs []forge.Job

	for _, s := range stages {
		jobs = append(jobs, s.Jobs...)
	}

	return stageStatus(jobs)
}

func phpPipeline(now time.Time, repo string, id int, sha, by string, started time.Duration, tests forge.PipelineStatus) *forge.Pipeline {
	deploy := forge.PipelineManual

	if tests == forge.PipelineFailed {
		deploy = forge.PipelineSkipped
	}

	return gitlabPipeline(now, id, sha, by, started,
		stage("build",
			job("composer-install", forge.PipelinePassed, 48*time.Second, gitlabJobURL(repo, id*10+1)),
			job("docker-build", forge.PipelinePassed, 112*time.Second, gitlabJobURL(repo, id*10+2))),
		stage("test",
			job("phpunit", tests, 190*time.Second, gitlabJobURL(repo, id*10+3)),
			job("phpstan", forge.PipelinePassed, 65*time.Second, gitlabJobURL(repo, id*10+4)),
			job("phpcs", forge.PipelinePassed, 22*time.Second, gitlabJobURL(repo, id*10+5))),
		stage("deploy",
			job("deploy-staging", deploy, 0, gitlabJobURL(repo, id*10+6))))
}

func promoTotalsMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/shop", 479, "fix: refresh cart totals after promo code removal (SHOP-877)", 25*time.Minute, 30*time.Hour)
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("bob", forge.ReviewReviewed), reviewer("carol", forge.ReviewPending)}
	d.SourceBranch = "fix/SHOP-877-promo-totals"
	d.HasConflicts, d.Merge, d.Diverged = true, forge.MergeConflicts, true
	d.PipelineStatus = forge.PipelineFailed
	d.ApprovalsRequired = 1
	d.Comments, d.ThreadsResolved, d.ThreadsResolvable = 11, 3, 6
	d.Additions, d.Deletions, d.Files, d.Commits = 92, 18, 4, 5
	d.Labels = []string{"bug", "checkout"}
	d.Description = "## What\n\n" +
		"Removing a promo code left the old discount in the cart totals, so checkout showed a price the order " +
		"did not charge (SHOP-877).\n\n" +
		"![Checkout totals after removing the promo code](/uploads/" + checkoutUpload + "/" + checkoutFile + ")\n\n" +
		"## How\n\n" +
		"- recalculate the totals in `PromoCodeService::remove()`\n" +
		"- drop the cached discount when the last code goes\n\n" +
		"## Checklist\n\n" +
		"- [x] unit tests for the cart totals\n" +
		"- [ ] update the API docs\n"
	d.Threads = promoTotalsThreads(now, d.URL)
	d.Pipeline = phpPipeline(now, "acme/shop", 20517, "9e4b7d2", "alice", 40*time.Minute, forge.PipelineFailed)

	return d
}

func promoTotalsThreads(now time.Time, link string) []forge.Thread {
	at := func(d time.Duration) time.Time { return now.Add(-d) }
	noteURL := func(id int) string { return fmt.Sprintf("%s#note_%d", link, id) }

	return []forge.Thread{
		systemNote("alice", at(27*time.Hour), "requested review from @bob and @carol"),
		{Resolvable: true, Resolved: true, File: "src/Cart/Totals.php", Line: 31, URL: noteURL(1101), Notes: []forge.Note{
			note("bob", at(26*time.Hour), "Rounding should happen once, at the end."),
			note("alice", at(25*time.Hour), "Done, it rounds in `Totals::grand()` now."),
		}},
		{Resolvable: true, File: "src/Cart/PromoCodeService.php", Line: 88, URL: noteURL(1102), Notes: []forge.Note{
			note("bob", at(5*time.Hour), "This runs inside the transaction. If `recalculate()` throws, the promo code is removed but the totals are not. Can we move it after commit?"),
			note("alice", at(4*time.Hour), "Good catch, moving it after commit."),
			note("bob", at(3*time.Hour), "Thanks! A test for the rollback would be nice too."),
		}},
		systemNote("alice", at(3*time.Hour), "added 2 commits"),
		{Resolvable: true, File: "src/Http/CartController.php", Line: 142, URL: noteURL(1103), Notes: []forge.Note{
			note("carol", at(2*time.Hour), "Should this return 409 instead of 400 when the promo code is already gone?"),
		}},
		{Resolvable: true, Resolved: true, URL: noteURL(1104), Notes: []forge.Note{
			note("carol", at(90*time.Minute), "Can we add a test for removing one of several promo codes?"),
			note("alice", at(80*time.Minute), "Added in 3f2a1c9."),
		}},
		{Resolvable: true, File: "tests/Cart/PromoCodeServiceTest.php", URL: noteURL(1105), Notes: []forge.Note{
			note("bob", at(70*time.Minute), "A data provider would keep these cases short."),
		}},
		systemNote("bob", at(60*time.Minute), "marked this merge request as ready"),
		{Resolvable: true, Resolved: true, URL: noteURL(1106), Notes: []forge.Note{
			note("carol", at(50*time.Minute), "Please add SHOP-877 to the changelog."),
			note("alice", at(45*time.Minute), "Added under Fixed."),
		}},
		{URL: noteURL(1107), Notes: []forge.Note{
			note("dave", at(30*time.Minute), "The phpunit failure is the flaky `StockSyncTest`, a retry should pass."),
		}},
	}
}

func stockFilterMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/shop", 482, "feat: add stock filter to product search (SHOP-1182)", 2*time.Hour, 50*time.Hour)
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("bob", forge.ReviewApproved), reviewer("carol", forge.ReviewApproved)}
	d.SourceBranch = "feature/SHOP-1182-stock-filter"
	d.Merge, d.PipelineStatus = forge.MergeReady, forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 2, 2
	d.Comments, d.ThreadsResolved, d.ThreadsResolvable = 6, 2, 2
	d.Additions, d.Deletions, d.Files = 240, 12, 6
	d.Labels = []string{"feature", "search"}
	d.Description = "Adds an **in stock only** toggle to the product search (SHOP-1182).\n\n" +
		"- new `in_stock` query parameter, off by default\n- the filter is kept in the URL\n"
	d.Threads = []forge.Thread{
		{Resolvable: true, Resolved: true, File: "src/Search/ProductQuery.php", Line: 54, URL: d.URL + "#note_2201", Notes: []forge.Note{
			note("carol", now.Add(-5*time.Hour), "Can we index `stock_qty`? The query plan shows a full scan."),
			note("alice", now.Add(-4*time.Hour), "Added the index in the same migration."),
		}},
	}
	d.Pipeline = phpPipeline(now, "acme/shop", 20533, "41c07aa", "alice", 2*time.Hour, forge.PipelinePassed)

	return d
}

func couponTestsMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/shop", 486, "test: cover the coupon expiry edge cases", 70*time.Minute, 4*time.Hour)
	d.Author, d.Assignees = user("bob"), users("alice", "bob")
	d.Reviewers = []forge.Reviewer{reviewer("carol", forge.ReviewApproved)}
	d.SourceBranch = "test/coupon-expiry"
	d.Merge, d.PipelineStatus = forge.MergeThreads, forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 1
	d.Comments, d.ThreadsResolvable = 2, 1
	d.Additions, d.Deletions, d.Files = 156, 3, 2
	d.Description = "Coupons that expire at midnight in another time zone were accepted for one more hour.\n"
	d.Threads = []forge.Thread{
		{Resolvable: true, File: "tests/Coupon/ExpiryTest.php", Line: 40, URL: d.URL + "#note_2301", Notes: []forge.Note{
			note("carol", now.Add(-80*time.Minute), "Could we freeze the clock instead of sleeping?"),
		}},
	}
	d.Pipeline = phpPipeline(now, "acme/shop", 20536, "62fd0a9", "bob", 75*time.Minute, forge.PipelinePassed)

	return d
}

func webhookRetryMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/billing", 126, "fix: retry failed webhook deliveries (BILL-330)", 8*time.Hour, 72*time.Hour)
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("dave", forge.ReviewPending)}
	d.SourceBranch = "fix/BILL-330-webhook-retry"
	d.Merge, d.PipelineStatus = forge.MergePipeline, forge.PipelineFailed
	d.ApprovalsRequired = 1
	d.Comments = 3
	d.Additions, d.Deletions, d.Files = 77, 15, 5
	d.Description = "Retries a failed webhook delivery three times with backoff (BILL-330).\n"
	d.Pipeline = phpPipeline(now, "acme/billing", 8801, "2b6e4d7", "alice", 8*time.Hour, forge.PipelineFailed)

	return d
}

func checkoutStepsMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/shop", 475, "Draft: split checkout steps into components", 3*time.Hour, 216*time.Hour)
	d.State, d.Merge = forge.StateDraft, forge.MergeDraft
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("dave", forge.ReviewPending)}
	d.SourceBranch = "feature/checkout-steps"
	d.PipelineStatus = forge.PipelineRunning
	d.ApprovalsRequired = 1
	d.Comments = 2
	d.Additions, d.Deletions, d.Files = 512, 340, 17
	d.Description = "Work in progress: one component per checkout step.\n"
	d.Pipeline = gitlabPipeline(now, 20540, "c81d3e0", "alice", 6*time.Minute,
		stage("build", job("composer-install", forge.PipelinePassed, 51*time.Second, gitlabJobURL("acme/shop", 205401))),
		stage("test",
			job("phpunit", forge.PipelineRunning, 0, gitlabJobURL("acme/shop", 205402)),
			job("phpstan", forge.PipelinePassed, 63*time.Second, gitlabJobURL("acme/shop", 205403))))

	return d
}

func invoiceRemindersMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/billing", 131, "feat: send invoice reminders after 14 days (BILL-342)", 5*time.Hour, 20*time.Hour)
	d.Author, d.Assignees = user("carol"), users("alice", "carol")
	d.Reviewers = []forge.Reviewer{reviewer("alice", forge.ReviewPending), reviewer("bob", forge.ReviewApproved)}
	d.SourceBranch = "feature/BILL-342-reminders"
	d.Merge, d.PipelineStatus = forge.MergeApproval, forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 2
	d.Comments, d.ThreadsResolved, d.ThreadsResolvable = 4, 1, 1
	d.Additions, d.Deletions, d.Files = 188, 9, 7
	d.Labels = []string{"feature", "billing"}
	d.Description = "Sends a reminder e-mail 14 days after an unpaid invoice was issued (BILL-342).\n"
	d.Pipeline = phpPipeline(now, "acme/billing", 8812, "5d2e9b1", "carol", 5*time.Hour, forge.PipelinePassed)

	return d
}

func phpBumpMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/billing", 128, "chore: bump php to 8.4", 40*time.Minute, 2*time.Hour)
	d.Author, d.Assignees = user("dave"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("carol", forge.ReviewApproved)}
	d.SourceBranch = "chore/php-8.4"
	d.Merge, d.NeedsRebase, d.Diverged = forge.MergeRebase, true, true
	d.PipelineStatus = forge.PipelinePending
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 1
	d.Additions, d.Deletions, d.Files = 14, 14, 3
	d.Description = "Moves the images and CI to PHP 8.4.\n"
	d.Pipeline = gitlabPipeline(now, 8820, "e07b6f3", "dave", time.Minute,
		stage("build", job("composer-install", forge.PipelinePending, 0, gitlabJobURL("acme/billing", 88201))))

	return d
}

func priceFormatterMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/shop", 490, "refactor: extract the price formatter", 90*time.Minute, 150*time.Hour)
	d.Author, d.Assignees = user("bob"), users("bob")
	d.Reviewers = []forge.Reviewer{reviewer("alice", forge.ReviewPending), reviewer("carol", forge.ReviewApproved)}
	d.SourceBranch = "refactor/price-formatter"
	d.Merge, d.PipelineStatus = forge.MergeApproval, forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 2
	d.Comments, d.ThreadsResolved, d.ThreadsResolvable = 3, 1, 2
	d.Additions, d.Deletions, d.Files = 130, 96, 9
	d.Description = "One `PriceFormatter` instead of three copies of the same rounding code.\n"
	d.Pipeline = phpPipeline(now, "acme/shop", 20529, "a19f4c2", "bob", 2*time.Hour, forge.PipelinePassed)

	return d
}

func vatRoundingMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/billing", 135, "fix: round VAT per line, not per invoice (BILL-355)", 7*time.Hour, 10*time.Hour)
	d.Author, d.Assignees = user("carol"), users("carol")
	d.Reviewers = []forge.Reviewer{reviewer("alice", forge.ReviewPending), reviewer("dave", forge.ReviewPending)}
	d.SourceBranch = "fix/BILL-355-vat-rounding"
	d.Merge, d.PipelineStatus = forge.MergePipeline, forge.PipelineFailed
	d.ApprovalsRequired = 1
	d.Comments, d.ThreadsResolvable = 1, 1
	d.Additions, d.Deletions, d.Files = 46, 21, 3
	d.Description = "Rounds VAT per invoice line, as the tax office expects (BILL-355).\n"
	d.Pipeline = phpPipeline(now, "acme/billing", 8807, "77ac310", "carol", 7*time.Hour, forge.PipelineFailed)

	return d
}

func refundDocsMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/docs", 61, "docs: describe the refund flow", 26*time.Hour, 98*time.Hour)
	d.Author, d.Assignees = user("alice"), users("bob")
	d.Reviewers = []forge.Reviewer{reviewer("carol", forge.ReviewPending)}
	d.SourceBranch = "docs/refund-flow"
	d.Merge, d.PipelineStatus = forge.MergeChecking, forge.PipelineNone
	d.ApprovalsRequired = 1
	d.Comments = 1
	d.Additions, d.Files = 120, 2
	d.Description = "How a refund moves from support to billing, with the states it passes through.\n"

	return d
}

func orderFiltersMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/shop-admin", 77, "fix: keep filters when paging the order list (SHOP-1201)", 30*time.Hour, 120*time.Hour)
	d.State, d.Merge = forge.StateMerged, forge.MergeMerged
	d.Author, d.Assignees = user("alice"), users("alice")
	d.Reviewers = []forge.Reviewer{reviewer("bob", forge.ReviewApproved)}
	d.SourceBranch = "fix/SHOP-1201-order-filters"
	d.PipelineStatus = forge.PipelinePassed
	d.ApprovalsGiven, d.ApprovalsRequired = 1, 1
	d.Comments, d.ThreadsResolved, d.ThreadsResolvable = 2, 1, 1
	d.Additions, d.Deletions, d.Files = 31, 8, 2
	d.Description = "The order list forgot its filters on page 2 (SHOP-1201).\n"
	d.Pipeline = phpPipeline(now, "acme/shop-admin", 3310, "0b8e2d4", "alice", 31*time.Hour, forge.PipelinePassed)

	return d
}

func csvExportMR(now time.Time) forge.Detail {
	d := gitlabMR(now, "acme/shop-admin", 74, "feat: export orders as CSV", 52*time.Hour, 336*time.Hour)
	d.State, d.Merge = forge.StateClosed, forge.MergeClosed
	d.Author, d.Assignees = user("bob"), users("alice")
	d.SourceBranch = "feature/order-csv"
	d.PipelineStatus = forge.PipelineCanceled
	d.Comments = 3
	d.Additions, d.Deletions, d.Files = 75, 2, 3
	d.Description = "Superseded by the reporting service.\n"

	return d
}
