#!/usr/bin/env bash
# Install Bubble Work skills and, with approval, the native tools.
set -eu
umask 077

usage() {
  printf 'Usage: curl -fsSL https://<host>/skill/install.sh | bash -s -- [--preview] [--skills-only] [--with-lead|--operator-only] [--with-collect|--without-collect] [claude|codex|both|desktop]\n'
}

tone() {
  local sgr="$4"
  case "${COLORTERM:-}:${TERM:-}" in
    truecolor:*|24bit:*|*:*direct*|*:*truecolor*) sgr="38;2;$2" ;;
    *:*256color*) sgr="38;5;$3" ;;
  esac
  printf -v "$1" '\033[%sm' "$sgr"
}

accent='' pink='' lavender='' light='' muted='' green='' peach='' reset='' rail='' fancy=0 columns=0
if [[ -t 1 && "${TERM:-dumb}" != dumb ]]; then
  fancy=1
  size=$(stty size 2>/dev/null </dev/tty) || size=''
  if [[ "${size##* }" =~ ^[1-9][0-9]*$ ]]; then columns=${size##* }; fi
  if [[ -z "${NO_COLOR:-}" ]]; then
    # Catppuccin Mocha, with approximate 256- and 16-color fallbacks.
    tone accent   '203;166;247' 183 95
    tone pink     '245;194;231' 225 35
    tone lavender '180;190;254' 147 94
    tone muted    '147;153;178' 246 2
    tone green    '166;227;161' 151 32
    tone peach    '250;179;135' 216 33
    light=$'\033[1m' reset=$'\033[0m'
  fi
  rail="${muted}│${reset}"
fi

banner() {
  [[ "$fancy" == 1 ]] || return 0
  printf '\n'
  if (( columns >= 67 )); then
    # Rounded by Nick Miners, from https://ascii.today/.
    printf '  %s%s%s\n' \
      "$pink"     ' ______        _     _     _           _  _  _             _' "$reset" \
      "$pink"     '(____  \      | |   | |   | |         (_)(_)(_)           | |' "$reset" \
      "$accent"   ' ____)  )_   _| |__ | |__ | | _____    _  _  _  ___   ____| |  _' "$reset" \
      "$accent"   '|  __  (| | | |  _ \|  _ \| || ___ |  | || || |/ _ \ / ___) |_/ )' "$reset" \
      "$lavender" '| |__)  ) |_| | |_) ) |_) ) || ____|  | || || | |_| | |   |  _ (' "$reset" \
      "$lavender" '|______/|____/|____/|____/ \_)_____)   \_____/ \___/|_|   |_| \_)' "$reset"
    printf '\n'
  fi
  printf '%s┌%s  %sBubble Work setup%s\n' "$accent" "$reset" "$light" "$reset"
  detail "Skills from this Bubble Work instance"
  if [[ "$preview" == 1 ]]; then
    detail "${peach}Preview${reset} · no files will be installed"
  fi
}

section() {
  if [[ "$fancy" == 1 ]]; then
    printf '%s\n%s◇%s  %s%s%s\n' "$rail" "$accent" "$reset" "$light" "$1" "$reset"
  else
    printf '\n== %s ==\n' "$1"
  fi
}

detail() { printf '%s  %s\n' "$rail" "$1"; }

prompt() {
  if [[ "$fancy" == 1 ]]; then
    printf '%s\n%s◆%s  %s %s%s%s ' "$rail" "$accent" "$reset" "$1" "$muted" "$2" "$reset"
  else
    printf '\n%s %s ' "$1" "$2"
  fi
}

status() { detail "${1}${2}${reset} $3"; }

finish() {
  if [[ "$fancy" == 1 ]]; then
    printf '%s\n%s└%s  %s\n' "$rail" "$accent" "$reset" "$1"
  else
    printf '\n%s\n' "$1"
  fi
}

agent_row() {
  local cursor=' ' box='[ ]'
  if [[ "$1" == "$focus" ]]; then cursor="${accent}›${reset}"; fi
  if [[ "$2" == 1 ]]; then box="${green}[✓]${reset}"; fi
  detail "$cursor $box $3"
}

mac_app_exists() {
  [[ -f "/Applications/$1.app/Contents/Info.plist" || -f "$HOME/Applications/$1.app/Contents/Info.plist" ]]
}

pick_targets() {
  local key nav i label box focus=0 menu=0 hint='Detected apps are preselected.'
  local -a labels=('Claude Code' 'Codex' 'Claude Desktop (ZIP)' 'ChatGPT Desktop (ZIP)')
  if command -v claude >/dev/null 2>&1 || [[ -x "$HOME/.local/bin/claude" ]]; then selected[0]=1; fi
  if command -v codex >/dev/null 2>&1; then selected[1]=1; fi
  if [[ "$(uname -s)" == Darwin ]]; then
    if mac_app_exists Codex; then selected[1]=1; fi
    if mac_app_exists Claude; then selected[2]=1; fi
    if mac_app_exists ChatGPT; then selected[3]=1; fi
  fi
  if [[ -n "$reset" && "$columns" -ge 44 ]]; then menu=1; fi
  section 'Which agents should receive the skills?'
  while :; do
    for (( i=0; i<4; i++ )); do
      label=${labels[i]}
      if [[ "$menu" == 1 ]]; then
        agent_row "$i" "${selected[i]}" "$label"
      else
        box='[ ]'; if [[ "${selected[i]}" == 1 ]]; then box='[x]'; fi
        detail "$((i + 1))  $box $label"
      fi
    done
    detail "${muted}${hint}${reset}"
    if [[ "$menu" == 1 ]]; then
      detail "${muted}↑↓ move · Space toggle · Enter confirm · q cancel${reset}"
      if ! IFS= read -rsn1 key <&3; then return 1; fi
    else
      prompt 'Toggle an agent:' '[1–4, Enter to confirm, q to cancel]'
      if ! IFS= read -r key <&3; then return 1; fi
    fi
    hint=''
    case "$key" in
      $'\033')
        if [[ "$menu" == 1 ]]; then
          nav=''
          if ! IFS= read -rsn2 -t 1 nav <&3; then return 1; fi
          case "$nav" in '[A'|'OA') focus=$(((focus + 3) % 4)) ;; '[B'|'OB') focus=$(((focus + 1) % 4)) ;; esac
        fi ;;
      ' ') if [[ "$menu" == 1 ]]; then selected[focus]=$((1 - selected[focus])); fi ;;
      [1-4]) i=$((key - 1)); selected[i]=$((1 - selected[i])) ;;
      '')
        if [[ "${selected[0]}${selected[1]}${selected[2]}${selected[3]}" != 0000 ]]; then return 0; fi
        hint='Select at least one agent.' ;;
      q|Q|$'\004') return 1 ;;
    esac
    # Four rows, the hint, and the keyboard controls.
    if [[ "$menu" == 1 ]]; then printf '\033[6F\033[J'; fi
  done
}

show_desktop_import() {
  if [[ "${selected[2]}${selected[3]}" == 00 ]]; then return 0; fi
  section 'Desktop apps · manual ZIP import'
  if [[ "${selected[2]}" == 1 ]]; then detail 'Claude Desktop'; fi
  if [[ "${selected[3]}" == 1 ]]; then detail 'ChatGPT Desktop'; fi
  detail 'Download the Operator and Grill Me ZIPs from Settings → Tokens, and the optional Lead or Collect ZIP.'
  detail "Import them in your app's Skills settings, if available. No desktop chat files are changed."
}

skill() {
  case "$1" in
    */collect/SKILL.md)
      cat <<'BUBBLE_WORK_COLLECT_EOF'
{{COLLECT_MD}}
BUBBLE_WORK_COLLECT_EOF
      ;;
    */bubble-work-grill/SKILL.md)
      cat <<'BUBBLE_WORK_GRILL_EOF'
{{GRILL_MD}}
BUBBLE_WORK_GRILL_EOF
      ;;
    */bubble-work-lead/SKILL.md)
      cat <<'BUBBLE_WORK_LEAD_EOF'
{{LEAD_MD}}
BUBBLE_WORK_LEAD_EOF
      ;;
    *)
      cat <<'BUBBLE_WORK_SKILL_EOF'
{{SKILL_MD}}
BUBBLE_WORK_SKILL_EOF
      ;;
  esac
}

begin='<!-- bubble-work:skill -->'
end='<!-- /bubble-work:skill -->'
default_note='Use the Bubble Work MCP connection with `bubble-work` for delivery and `bubble-work-grill` to stress-test decisions.'
editor_file='' native_stage=''
cleanup() {
  if [[ -n "$editor_file" ]]; then rm -f -- "$editor_file"; fi
  if [[ -n "$native_stage" ]]; then rm -rf -- "$native_stage"; fi
}
trap cleanup EXIT

# Replaced with shell-quoted values by the instance.
# shellcheck disable=SC1083
base={{BASE_URL}}
# shellcheck disable=SC1083
native_files={{NATIVE_FILES}}
cli_path="${BW_HOME:-$HOME/.bubble}/bin/bw"
app_path="$HOME/Applications/BubbleBar.app"
cli_asset='' bar_asset=''
bundle=0 install_cli=0 install_bar=0

has_asset() { [[ " $native_files " == *" $1 "* ]]; }

pick_native() {
  [[ "$skills_only" == 0 ]] || return 0
  local os arch choice label
  case "$(uname -s)" in Darwin) os=darwin ;; Linux) os=linux ;; *) return 0 ;; esac
  case "$(uname -m)" in x86_64|amd64) arch=amd64 ;; arm64|aarch64) arch=arm64 ;; *) return 0 ;; esac
  cli_asset="bw-$os-$arch"
  has_asset "$cli_asset" || return 0
  label='bw CLI'
  if [[ "$os" == darwin ]] && has_asset BubbleBar.zip; then
    local mac_version
    mac_version=$(sw_vers -productVersion) || mac_version=''
    if [[ "${mac_version%%.*}" =~ ^[0-9]+$ ]] && (( ${mac_version%%.*} >= 13 )); then
      bar_asset=BubbleBar.zip
      label='bw CLI + BubbleBar'
    fi
  fi
  bundle=1
  if [[ "$interactive" == 1 ]]; then
    section 'Optional native tools'
    detail 'MCP is enough for routine work; add bw if you want a local checkout.'
    prompt "Include $label?" '[y/n, Enter = yes]'
    IFS= read -r choice <&3 || choice=n
    case "$choice" in ''|y|Y|yes|YES) ;; *) bundle=0 ;; esac
  fi
  if [[ "$bundle" == 1 ]]; then
    if [[ ! -L "$cli_path" && ( ! -e "$cli_path" || -f "$cli_path" ) ]]; then install_cli=1; fi
    if [[ -n "$bar_asset" && ! -e "$app_path" && ! -L "$app_path" ]]; then install_bar=1; fi
  fi
}

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi | awk '{print $1}'
}

verified_download() {
  local name="$1" path="$2" want got
  want=$(awk -v f="$name" '$2 == f { print $1 }' "$native_stage/SHA256SUMS")
  if [[ ! "$want" =~ ^[0-9a-f]{64}$ ]]; then
    printf 'No usable SHA-256 for %s. Nothing was installed.\n' "$name" >&2
    return 1
  fi
  curl --proto '=https,http' --proto-redir '=https' -fsSL "$base/bw/$path" -o "$native_stage/$name"
  got=$(sha256 "$native_stage/$name")
  if [[ "$got" != "$want" ]]; then
    printf 'SHA-256 mismatch for %s. Nothing was installed.\n' "$name" >&2
    return 1
  fi
}

stage_native() {
  [[ "$preview" == 0 && ( "$install_cli" == 1 || "$install_bar" == 1 ) ]] || return 0
  native_stage=$(mktemp -d)
  curl --proto '=https,http' --proto-redir '=https' -fsSL "$base/bw/SHA256SUMS" -o "$native_stage/SHA256SUMS"
  if [[ "$install_cli" == 1 ]]; then
    local target="${cli_asset#bw-}"
    verified_download "$cli_asset" "download/${target%-*}/${target##*-}"
  fi
  if [[ "$install_bar" == 1 ]]; then
    verified_download "$bar_asset" "$bar_asset"
    ditto -x -k "$native_stage/$bar_asset" "$native_stage/app"
    codesign --verify --deep --strict "$native_stage/app/BubbleBar.app"
  fi
}

install_native() {
  [[ "$install_cli" == 1 || "$install_bar" == 1 ]] || return 0
  section 'Native tools'
  if [[ "$install_cli" == 1 ]]; then
    if [[ "$preview" == 1 ]]; then
      status "$green" '+' "Would install $cli_path"
    else
      if [[ -L "$cli_path" || ( -e "$cli_path" && ! -f "$cli_path" ) ]]; then
        printf 'Cannot install over %s.\n' "$cli_path" >&2; return 1
      fi
      mkdir -p -- "${cli_path%/*}"
      chmod 755 "$native_stage/$cli_asset"
      mv -f -- "$native_stage/$cli_asset" "$cli_path"
      status "$green" '+' "Installed $cli_path"
    fi
  fi
  if [[ "$install_bar" == 1 ]]; then
    if [[ "$preview" == 1 ]]; then
      status "$green" '+' "Would install $app_path"
    else
      mkdir -p -- "${app_path%/*}"
      mv -n -- "$native_stage/app/BubbleBar.app" "${app_path%/*}/"
      if [[ -d "$native_stage/app/BubbleBar.app" ]]; then
        status "$muted" '=' "Kept existing $app_path"
      else
        status "$green" '+' "Installed $app_path"
      fi
    fi
  fi
}

block() {
  printf '%s\n%s\n%s\n' "$begin" "$note" "$end"
}

skill_action() {
  local dest="$1"
  # Preview rehearses a fresh installation, even if the skill is already there.
  if [[ "$preview" == 1 || ( ! -e "$dest" && ! -L "$dest" ) ]]; then
    printf 'install'
  elif [[ -f "$dest" ]] && cmp -s "$dest" <(skill "$dest"); then
    printf 'keep'
  else
    printf 'skip'
  fi
}

install_skill() {
  local dest="$1"
  if [[ "$preview" == 1 ]]; then
    status "$green" '+' "Would install $dest"
    return 0
  fi
  mkdir -p -- "${dest%/*}"
  if ! (set -C; skill "$dest" > "$dest"); then
    printf 'Could not create %s without overwriting it.\n' "$dest" >&2
    return 1
  fi
  status "$green" '+' "Installed $dest"
}

show_guidance() {
  detail "Proposed addition to $1 (optional):"
  printf '\n'
  block
}

linked_guidance_target() {
  local path="$1" dir link hops=0
  if [[ "$path" != /* ]]; then path="$PWD/$path"; fi
  while :; do
    dir=$(cd -P -- "${path%/*}/" && pwd -P) || return 1
    path="${dir%/}/${path##*/}"
    if [[ ! -L "$path" ]]; then
      [[ -f "$path" && -O "$path" && -w "$path" ]] || return 1
      printf '%s\n' "$path"
      return 0
    fi
    (( hops < 40 )) || return 1
    hops=$((hops+1))
    link=$(readlink "$path") || return 1
    case "$link" in /*) path="$link" ;; *) path="$dir/$link" ;; esac
  done
}

offer_guidance() {
  local client="$1" instructions="$2" note="$default_note" answer linked=''
  local -a editor
  section "$client · optional guidance"
  if [[ -L "$instructions" ]]; then
    linked="$instructions"
    if ! instructions=$(linked_guidance_target "$linked" 2>/dev/null); then
      status "$peach" '!' "$linked does not resolve to a writable regular file you own. Left it untouched."
      show_guidance "$linked"
      return 0
    fi
    detail "$linked → $instructions"
  elif [[ -e "$instructions" && ! -f "$instructions" ]]; then
    status "$peach" '!' "$instructions is not a regular file. Left it untouched."
    show_guidance "$instructions"
    return 0
  fi
  if [[ "$preview" == 0 && -f "$instructions" ]] && grep -Fqx -- "$begin" "$instructions"; then
    status "$muted" '=' "Bubble guidance is already in $instructions. Left it untouched."
    return 0
  fi
  show_guidance "$instructions"
  [[ "$interactive" == 1 ]] || return 0
  while :; do
    prompt 'Append this guidance?' '[y/N/e to edit]'
    IFS= read -r answer <&3 || return 0
    case "$answer" in
      y|Y|yes|YES)
        if [[ "$preview" == 1 ]]; then
          status "$green" '+' "Would append guidance to $instructions"
        else
          if [[ -L "$instructions" || ( -e "$instructions" && ! -f "$instructions" ) ]] ||
            [[ -n "$linked" && "$(linked_guidance_target "$linked" 2>/dev/null)" != "$instructions" ]]; then
            status "$peach" '!' 'The guidance target changed. Nothing was appended.'
            return 0
          fi
          mkdir -p -- "${instructions%/*}"
          { if [[ -s "$instructions" ]]; then printf '\n\n'; fi; block; } >> "$instructions"
          status "$green" '+' "Appended guidance to $instructions"
        fi
        break ;;
      e|E)
        if [[ -z "$editor_file" ]]; then editor_file=$(mktemp); fi
        printf '%s\n' "$note" > "$editor_file"
        IFS=' ' read -r -a editor <<< "${VISUAL:-${EDITOR:-vi}}"
        if "${editor[@]}" "$editor_file" <&3 >&3 2>&3; then
          note=$(<"$editor_file")
          show_guidance "$instructions"
        else
          printf 'The editor failed. The preview has not changed.\n' >&2
        fi ;;
      *)
        if [[ "$preview" == 1 ]]; then
          status "$muted" '-' 'Would leave instructions unchanged.'
        else
          status "$muted" '-' "Left $instructions unchanged. The skill is still installed."
        fi
        break ;;
    esac
  done
}

preview=0 skills_only=0
with_lead='' with_collect=''
while :; do
  case "${1:-}" in
    --preview) preview=1 ;;
    --skills-only) skills_only=1 ;;
    --with-lead) with_lead=1 ;;
    --operator-only) with_lead=0 ;;
    --with-collect) with_collect=1 ;;
    --without-collect) with_collect=0 ;;
    *) break ;;
  esac
  shift
done
case "${1:-}" in -h|--help) usage; exit 0 ;; esac
if (( $# > 1 )); then usage >&2; exit 2; fi
target="${1:-}"
case "$target" in ''|claude|codex|both|desktop) ;; *) usage >&2; exit 2 ;; esac
interactive=0
if [[ "$target" != desktop && ( "$preview" == 0 || -t 1 ) ]]; then
  if { exec 3<>/dev/tty; } 2>/dev/null; then
    interactive=1
  elif [[ "$preview" == 0 ]]; then
    printf 'No interactive terminal. Use --preview to see the proposed changes. Nothing was written.\n' >&2
    exit 1
  fi
fi
if [[ -z "$target" && "$interactive" == 0 ]]; then target=both; fi
banner
# Claude Code, Codex, Claude Desktop (ZIP), ChatGPT Desktop (ZIP).
selected=(0 0 0 0)
case "$target" in
  claude) selected[0]=1 ;;
  codex) selected[1]=1 ;;
  both) selected=(1 1 0 0) ;;
  desktop) selected=(0 0 1 1) ;;
  '')
    if ! pick_targets; then
      finish 'Selection cancelled. No changes made.'
      exit 0
    fi ;;
esac
if [[ "${selected[0]}${selected[1]}" == 00 ]]; then
  show_desktop_import
  finish 'Connect to the Bubble Work MCP server in Settings → Tokens.'
  exit 0
fi

if [[ -z "$with_lead" && "$interactive" == 1 ]]; then
  prompt 'Add the Lead skill to Operator + Grill Me?' '[y/n, Enter = yes]'
  if IFS= read -r answer <&3; then
    case "$answer" in ''|y|Y|yes|YES) with_lead=1 ;; esac
  fi
fi
if [[ -z "$with_collect" && "$interactive" == 1 ]]; then
  prompt 'Add the /collect skill for publishing Reports?' '[y/n, Enter = yes]'
  if IFS= read -r answer <&3; then
    case "$answer" in ''|y|Y|yes|YES) with_collect=1 ;; esac
  fi
fi
if [[ "$with_lead" == 1 ]]; then
  default_note='Use the Bubble Work MCP connection with `bubble-work` for delivery, `bubble-work-lead` to shape cycle bets, and `bubble-work-grill` to stress-test decisions.'
fi

clients=() destinations=() instructions_files=() actions=()
add_target() {
  local grill="${2%/bubble-work/SKILL.md}/bubble-work-grill/SKILL.md"
  clients+=("$1 · Operator" "$1 · Grill Me")
  destinations+=("$2" "$grill")
  instructions_files+=("$3" '')
  actions+=("$(skill_action "$2")" "$(skill_action "$grill")")
  if [[ "$with_collect" == 1 ]]; then
    local collect="${2%/bubble-work/SKILL.md}/collect/SKILL.md"
    clients+=("$1 · Collect")
    destinations+=("$collect")
    instructions_files+=('')
    actions+=("$(skill_action "$collect")")
  fi
  if [[ "$with_lead" == 1 ]]; then
    local lead="${2%/bubble-work/SKILL.md}/bubble-work-lead/SKILL.md"
    clients+=("$1 · Lead")
    destinations+=("$lead")
    instructions_files+=('')
    actions+=("$(skill_action "$lead")")
  fi
}
if [[ "${selected[0]}" == 1 ]]; then
  claude_dir="${CLAUDE_CONFIG_DIR:-$HOME/.claude}"
  add_target 'Claude Code' "$claude_dir/skills/bubble-work/SKILL.md" "$claude_dir/CLAUDE.md"
fi
if [[ "${selected[1]}" == 1 ]]; then
  codex_dir="${CODEX_HOME:-$HOME/.codex}"
  codex_instructions="$codex_dir/AGENTS.md"
  if [[ -s "$codex_dir/AGENTS.override.md" ]]; then codex_instructions="$codex_dir/AGENTS.override.md"; fi
  add_target 'Codex' "$HOME/.agents/skills/bubble-work/SKILL.md" "$codex_instructions"
fi

pick_native
section 'Installation summary'
detail 'Scope: your user account · no login, MCP configuration or permission changes'
pending=0
if [[ "$bundle" == 1 ]]; then
  if [[ "$install_cli" == 1 ]]; then
    action='Install'; pending=1
    if [[ -f "$cli_path" ]]; then action='Replace'; fi
    detail "$action bw: $cli_path"
  else
    detail "Keep existing path untouched: $cli_path"
  fi
  if [[ "$install_bar" == 1 ]]; then
    detail "Install BubbleBar: $app_path"; pending=1
  elif [[ -n "$bar_asset" ]]; then
    detail "Keep existing BubbleBar: $app_path"
  fi
  if [[ -z "$bar_asset" ]]; then detail 'BubbleBar was not offered (requires the macOS 13+ package).'; fi
elif [[ "$skills_only" == 0 ]] && { [[ -z "$cli_asset" ]] || ! has_asset "$cli_asset"; }; then
  detail 'This instance has no bw build for this system. Skills only.'
else
  detail 'Skills only by choice. No native tools installed.'
fi
for (( i=0; i<${#clients[@]}; i++ )); do
  case "${actions[i]}" in
    install) action='Install'; pending=1 ;;
    keep) action='Already installed' ;;
    skip) action='Keep existing skill untouched' ;;
  esac
  detail "${light}${clients[i]}${reset} · $action"
  detail "  ${destinations[i]}"
  if [[ -n "${instructions_files[i]}" && "${actions[i]}" != skip ]]; then
    detail "  Optional guidance: ${instructions_files[i]}"
  fi
done

if [[ "$interactive" == 1 && "$pending" == 1 ]]; then
  prompt 'Proceed with installation?' '[y/n, Enter = install]'
  IFS= read -r answer <&3 || answer=n
  case "$answer" in ''|y|Y|yes|YES) ;; *) finish 'Installation cancelled. No changes made.'; exit 0 ;; esac
  stage_native
  install_native
  section 'Skill files'
  for (( i=0; i<${#clients[@]}; i++ )); do
    if [[ "${actions[i]}" == install ]]; then install_skill "${destinations[i]}"; fi
  done
fi

for (( i=0; i<${#clients[@]}; i++ )); do
  if [[ -n "${instructions_files[i]}" && ( "${actions[i]}" != skip || "$with_lead" == 1 ) ]]; then
    offer_guidance "${clients[i]}" "${instructions_files[i]}"
  fi
done

show_desktop_import
section 'Connect to the Bubble Work MCP server'
detail "$base/mcp"
detail 'In Settings → Tokens, copy the connection prompt into your agent (Work for routine use; Full for pitch drafting).'
if [[ "$install_cli" == 1 ]]; then
  printf '%s  Optional CLI sign-in: %q login %q\n' "$rail" "$cli_path" "$base"
fi
if [[ -n "$bar_asset" && "$bundle" == 1 ]]; then
  printf '%s  Open BubbleBar when ready: open %q\n' "$rail" "$app_path"
fi
detail 'No login, shell configuration, or login item has been changed.'
if [[ "$preview" == 1 && "$interactive" == 1 ]]; then
  finish "${peach}Preview complete${reset} · rerun without --preview to install."
elif [[ "$interactive" == 1 ]]; then
  finish 'Setup complete.'
fi
