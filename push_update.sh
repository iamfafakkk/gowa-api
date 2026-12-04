#!/bin/sh
ssh root@192.168.90.3 'export PATH="$PATH:/usr/local/go/bin:$HOME/.local/share/pnpm"; [ -s "$HOME/.nvm/nvm.sh" ] && . "$HOME/.nvm/nvm.sh" >/dev/null 2>&1; cd gowa-api; ./update.sh'
