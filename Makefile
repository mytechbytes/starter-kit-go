# Shortcuts from the top folder. Each server has its own Makefile and does its own work; this only passes the task on,
# so that `make up` here is `make up` in the server's folder.
#
#   make up                  starts the server

# Which server: the one that is here, and the first by name where there is more than one.
BACKEND ?= $(firstword $(patsubst backend-%/Makefile,%,$(wildcard backend-*/Makefile)))
SERVER   = backend-$(BACKEND)

ifeq ($(wildcard $(SERVER)/Makefile),)
$(error There is no $(SERVER)/ here)
endif

.PHONY: help

help: ## Show the tasks
	@echo "Tasks of the server in $(SERVER)/, run from here or there:"
	@$(MAKE) --no-print-directory -C $(SERVER) help

# Every other task is the server's. The first line keeps make from asking the server how to make this file.
Makefile: ;

%: FORCE
	@$(MAKE) --no-print-directory -C $(SERVER) $@

FORCE: ;
