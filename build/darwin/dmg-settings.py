# Layout of the macOS disk image, read by dmgbuild (see make-dmg.sh).
# The window shows the app on the left and a link to Programme on the right;
# the background draws the arrow between them.
import os.path

app = defines["app"]
appname = os.path.basename(app)

format = "UDZO"
files = [app]
symlinks = {"Applications": "/Applications"}
hide_extension = [appname]

background = defines["background"]
window_rect = ((200, 120), (600, 400))
default_view = "icon-view"
show_status_bar = False
show_tab_view = False
show_toolbar = False
show_pathbar = False
show_sidebar = False
icon_size = 112
text_size = 13
icon_locations = {appname: (150, 190), "Applications": (450, 190)}
