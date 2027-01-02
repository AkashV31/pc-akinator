# User guide

## The first scan

The first scan starts by itself and can take a few minutes. It looks in your home folder for projects, and in the places that AI tools and development apps use. It only reads.

Projects on another drive are found once you add their folder: choose **Folders** at the bottom left, open the folder, and choose **Add this folder**.

On a Mac, macOS asks before it lets the app look in the Desktop, Documents and Downloads folders. Folders you refuse are left out.

## Bubbles

The area of a bubble is the space it takes. Very small ones are drawn a little larger, so that you can click them, and show only the start of their name: point at one to see all of it. Many small ones together are grouped, by project or by name. The number in brackets says how many are inside.

Well-known apps show their logo. The smallest bubbles of apps show only the logo. Models, caches and environments show the logo of the app or language they belong to, where there is room for it, and Docker containers that of their image.

- Click a bubble to open it: first the app, then what it stores, then its folders and files.
- Go back with the path at the top, **Back**, or Esc.
- The buttons at the top group the bubbles by app, project, type or date added.
- The panel on the right explains what is selected: what it is for, which project uses it, and how to get it back if you remove it.
- **Open in Explorer** opens the folder. On a Mac the button says **Open in Finder**, on Linux **Open in file manager**.

![One project and what it holds](images/project.png)

## Insights

**What's new** compares the last scan with an earlier one. Green is new, orange grew. Things you only moved or renamed don't count. If the last scan is about a day old, opening the app starts another. When 1 GB or more was added, a line above the bubbles says so.

![New downloads](images/whats-new.png)

**Forgotten** lists projects you haven't edited for one month to a year, and shared models that only those projects mention. **Tick what can be rebuilt** ticks packages, environments and build output. Your code stays.

**Duplicates** finds the same thing stored more than once:

- Model and data files are compared byte by byte before you can tick one, and you can't tick the last one there. If you tick the last copy somewhere else, the app says that none would be left before it removes it.
- A package can't be removed from one environment alone, so for packages you see which projects have it.

**Over time** draws the total at each scan and lists the apps that grew most.

![Total at each scan](images/over-time.png)

## Libraries

A plain list of the Python and Node.js packages in your projects, with their versions and sizes. Choose a project at the top to do more with it.

![Libraries of a project](images/libraries.png)

**Check for updates and problems** looks up each library. Versions that came out in the last seven days are not suggested for Python, and you are warned about them for Node.js, because harmful versions are mostly found in their first days. **Small updates** keep the first version number, so they should not break your code.

Click a library to update it, to choose any other version, newer or older, or to open its folder. To add one, type its exact name under **Install a library**.

Before anything changes you see a list of everything that would change, with:

- the date each version was published
- the public code it was built from, when PyPI or npm has proof of it
- known security problems
- other libraries that would no longer fit
- warnings about names that look like a popular library, new libraries, and rarely used npm packages

A library that is known to be harmful, or whose checksum is wrong, can't be installed.

**Go back** takes back the newest change, then the one before it. For Node.js that only works while `package.json` and `package-lock.json` are as the app left them.

Some things are left to other tools:

- Projects that use uv, Poetry, Pipenv, PDM, pnpm, Yarn or Bun, and Conda environments. You can look at them and check them, and the app shows the command to use.
- Python packages without a ready-made file, because installing those runs their code.
- Setup programs of Node.js packages. A few packages, such as Electron, need theirs. If you trust the package, run `npm rebuild <name>`.

`requirements.txt` is not changed for you. The app tells you when it still asks for the old version.

### Security check

**Check everything**, beside the list of all projects, looks up every installed version in one go. That includes copies inside other packages, and packages installed for the whole computer. Click a result to see what is wrong, which version fixes it, and where it is.

If a library is marked **Harmful**, it may already have run. The app then lists what to do. Removing it is not enough.

A clean result means that nobody has reported a problem yet. Check again now and then. It covers Python and Node.js packages only. If a list can't be reached, you see an error and not a clean result.

## Docker

Start Docker first. Each container is a bubble inside the bubble of its project. Click one to see its image, volumes and own files, and to delete it. The other tabs show images, volumes and the build cache.

![Containers by project](images/docker.png)

Docker deletes permanently. A volume can hold a database, so the app never deletes one unless you choose it.

On Windows and macOS, Docker keeps everything in one disk file, which may not shrink right after you delete something.

## Clean up

Click bubbles to tick them, or their names in the list on the right. A second click takes the tick off. You can tick things on the other pages too. Then press **Remove** at the bottom.

- **Easy to get back** means a tool rebuilds or downloads it again.
- **Check first** means you may not get it back, such as your own models and old chats.
- **View only** can't be removed here, because deleting it by hand would break an app.

You choose between the Recycle Bin or Trash, which is the default, and deleting for good. Space is only free once the Recycle Bin or Trash is emptied. Ollama models are always deleted for good, by Ollama itself.

![Choosing what to remove](images/clean-up.png)

## Search

Press Ctrl+K, or Cmd+K on a Mac, on any page. Search finds projects, packages, models, containers and folders. Without a search word, the page lists everything.

![Search results](images/search.png)

## History

Everything you removed is listed with how to get it back. For a Python environment, the exact list of packages is kept as well.

## Watch for big downloads

This is off until you turn it on: choose **Watch** at the bottom left, then **Turn on**. A small icon then stays next to the clock, or in the menu bar on a Mac, after you close the window. When a project or app has grown by 1 GB, or the size you choose, you get a message such as "chat-bot grew by 2.4 GB". Click it to open the app.

- It looks at the free space twice a minute, which costs almost nothing. It scans when much of it is gone and the download seems to be over, and every six hours.
- The first look only remembers what is there. Small growth adds up until it is worth a message. Things you moved or renamed don't count.
- It removes nothing and doesn't go online.
- Click the icon for **Check now** and **Stop watching**. The Watch dialog lists the last messages.
- With **Start it when I sign in**, it comes back after a restart.

Not included: installed programs, and containers of Docker on Linux. On a Mac, the messages come from Script Editor, and macOS may ask to allow them first; the icon shows **!** as well. Some Linux desktops, such as plain GNOME, have no place for the icon, but the messages still appear.

Turn the watch off before you delete or replace the program. When you start a newer version, it takes over the watch.

## Colors

**Colors**, at the bottom left, has four palettes and a light and a dark setting.

![The dark setting](images/dark.png)

## Without a window

```
pc-akinator-linux --scan [folder]
pc-akinator-linux --scan --json [folder]
```

prints a report, for example on a server.

## Questions

**Does removing `node_modules` or an environment break my project?**
It stops running until you install the packages again. The panel shows the command.

**Why does a model say that no project mentions it?**
Its name doesn't appear in the code that was found. A name that is put together while the program runs is missed, so check before you remove it.

**A folder is missing.**
Add it under Folders. If you moved a download folder with a setting such as `HF_HOME` on a Mac, start the app from the terminal, because apps opened from Finder don't see such settings.

**Are iCloud and OneDrive files counted?**
Only those stored on your computer. Files that are only online are skipped and never downloaded.

**Why does the app ask whether I trust a project?**
To change libraries it has to start the project's own Python, or npm inside the project. Someone else's project could have a harmful one.

**Can it open twice?**
No. Starting it again brings back the window that is already open.

**Where does the app keep its own data?**

| System | Folder |
| --- | --- |
| Windows | `%LOCALAPPDATA%\PC-Akinator` |
| macOS | `~/Library/Application Support/PC-Akinator` |
| Linux | `~/.local/share/pc-akinator` |

To remove PC Akinator, turn off the watch if it is on, then delete the program and this folder.
