// Package github reads and acts on pull requests through the gh CLI, which holds
// the user's credentials.
// It must not call gh outside runGH or ghCommand, which bound each call.
// Entry points: GetPRForBranch, SearchAssignedPRs, BulkApprove, BulkAutoMerge.
package github
