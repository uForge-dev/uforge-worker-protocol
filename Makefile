.PHONY: test vet workflow-ci

test:
	GOTOOLCHAIN=local go test ./...

vet:
	GOTOOLCHAIN=local go vet ./...

# Run this repo's GitHub Actions workflows locally with act
# (scripts/run-workflow.sh; needs act + a running Docker daemon).
# --action-offline-mode reuses the action cache in ~/.cache/act
# instead of re-cloning every `uses:` action on each run. Extra
# act args pass through WORKFLOW_ACT_ARGS, e.g.
#   make workflow-ci WORKFLOW_ACT_ARGS="-j go"
# release.yml deliberately has no target: it bumps ProtocolVersion,
# tags and pushes — never run that locally. dependabot-automerge.yml
# likewise: it only fires for dependabot[bot] PRs and merges via
# `gh`, so a local act run either skips the job (synthetic
# pull_request payload) or, with a real token, would merge for real.
WORKFLOW_ACT_ARGS ?=

workflow-ci:
	./scripts/run-workflow.sh ci.yml -- --action-offline-mode $(WORKFLOW_ACT_ARGS)
