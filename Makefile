## hooks: activate the git hooks (conventional commit + gofmt/build gate).
.PHONY: hooks
hooks:
	git config core.hooksPath .githooks
	@echo "git hooks enabled: .githooks (commit-msg, pre-commit)"
