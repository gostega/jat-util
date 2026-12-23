set -e
git init -q --bare tunes.git; git init -q -b main tunes; cd tunes; git remote add origin ../tunes.git
git config user.name "Sam Rivera"; git config user.email sam@example.com
c() { git commit -q --allow-empty -m "$1"; }
printf '# Changelog\n\n## v1.2.0 — 2026-11-02\n\n### Added\n\n- Playlists can be exported.\n\nUpgrade: nothing to do\n' > CHANGELOG.md; git add .; c 'CHANGELOG: add v1.2.0'
git tag -am v1.2.0 v1.2.0
c 'search: match artist names too

Changelog: added
Release-Note: Search now finds artists as well as song titles.
Upgrade: nothing to do'
c 'tests: tidy the fixtures'
c 'player: stop skipping the last second

Changelog: fixed
Release-Note: Songs play to the very end.
Upgrade: nothing to do'
git push -q --tags origin main
