# The depot desk's page

The depot desk (`../README.md`) as one web page, which the Electron and Tauri builds show. It
keeps nothing itself: `window.depot`, which the app around it gives (Electron's preload; under
Tauri, its commands), loads and saves the arrivals and the service level, and turns the Depot
menu's Close day on and off.

What the page does for accessibility, and why:

- The switch is a button with `role="switch"`, and its look is a shape: text that CSS
  generates (`::before`) joins an element's accessible name.
- The arrivals list has `role="list"`: WebKit drops a list's role when its style drops its
  bullets.
- The signature pad is a canvas with `role="img"` and a label.
- The table of the parcels expected today comes onto the page whole, with its rows, made by
  the page's script: WebKitGTK shows assistive technology none of the rows added to a table it
  has already read, and it reads the page when it will. A table in the page's HTML that the
  script filled had its header row only whenever the page was read between the two, on a slow
  machine now and then.
