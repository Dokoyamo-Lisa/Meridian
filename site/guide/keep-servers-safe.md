# Keep your servers safe

Every server's agent checks its server every 15 minutes for signs of a break-in or abuse: a
crypto-miner, a program running from a temporary folder, a new account or SSH key, SSH that takes
passwords, a port another program took, a changed sign-in rule, a scheduled task someone added, and more. It tells you what it
found; **you decide**. Where the server can do something about it, the panel offers a protective
step, which runs only when you click it and confirm.

You need: agent 1.0 or later for the checks, **1.3.1** for protective steps and the newest checks
(**Settings › Updates › Upgrade all agents** - nobody is disconnected).

## 1. See what was found

- **Audit › Health**: every server's risks, open ones first, with filters for **Status**,
  **Severity** and server. **Mark all as read** acknowledges everything listed at once.
- **On the server's page**, only while something high or critical is open there.
- **Overview › Needs attention** lists high and critical risks, and the **Health risks**
  notifications send them to you (**Settings › Notifications**).

The first check after an agent starts records what is normal on the server; from then on it reports
what changes.

**You should see** each risk with its severity (**critical**, **high**, **warning**, **info**), what
was found, when, and *still so* while it lasts.

**What was seen** under a risk about a program opens what the server noted the first time: which program, since when, with
whose rights, who started it. It stays there after the program is gone.

![Audit › Health: risks found on a server, each with its protective step and how the last one went](../img/guide/health-risks.webp)

## 2. Decide about each risk

| Button | Means |
|---|---|
| **Acknowledge** | Seen. If it happens again, it is flagged again. |
| **Expected…** | It is yours - a port you opened, your own SSH key, your own service. Never flagged again **On** *this server* **only**, or **On every server** (servers added later too). |
| **Open again** | Undoes either. |

> **Careful:** Only mark expected what you know is yours. A risk may be a real break-in.

## 3. Take a protective step

A risk the server can do something about has a red button:

| Button | Does | Undo |
|---|---|---|
| **Stop it…** | Stops the process (a miner, a program from a temporary folder...). A program outside the system folders goes into quarantine. | The program comes back; the process stays stopped. |
| **Remove this key…** | Takes the SSH key out of its `authorized_keys`. | The key goes back. |
| **Lock** *account*… | Neither a password nor an SSH key gets in any more; what it runs stops. | Unlocked. |
| **Turn it off…** | Stops a service and keeps it from starting at boot. | On again. |
| **Move to quarantine…** | Moves a scheduled task, a sign-in script or a dangerous program file where nothing can use it. | Put back. |
| **SSH: keys only…** | SSH stops taking passwords; only keys sign in. Open sessions stay. | SSH takes passwords again. |
| **Block** *N addresses*… | The addresses guessing SSH passwords can no longer reach SSH on this server. | Unblocked. |

1. Press the button.
2. Read the confirmation: it says exactly what happens, on which server. Press the button there to
   confirm.

   ![Stop it? The confirmation says what happens on which server, and that the server checks again first](../img/guide/protect-confirm.webp)

**You should see** under the risk *Stop /tmp/.x/xmrig: on its way to the server*, then **done** (or
**not done**, with the server's reason), and who asked. The risk is acknowledged; the timeline keeps
the step.

To undo: **Undo** next to it, and confirm.

## 4. Let the server guard itself

For what production servers meet every day - password guessing over SSH, crypto-miners - the agent
can act **by itself**, once you turn that on for a server (agent 1.4). A server you add starts
with all of them but the one that stops programs.

1. Open **Security** › **Protection**: every server is a row. (The same choices are on each server's
   page, under **Security mode**.)
2. Tick what the agent may do - in a server's row, at the top for all servers, or in the row
   **New servers** for the ones you add later:

   | Choice | Then the agent |
   |---|---|
   | **Block addresses that keep guessing SSH passwords** | Shuts an address out of SSH for an hour after 5 failed sign-ins within 10 minutes - for a day when it comes back three times. |
   | **SSH by keys only** | Makes SSH take keys only. It checks first that an account which may sign in has a key, so nobody is locked out. |
   | **Stop crypto-miners at once** | Stops a known crypto-miner the moment the health check finds it and moves its program into quarantine - instead of waiting for your click. Off unless you tick it. |
   | **Keep the kernel’s settings safe** | Refuses forged routes and keeps ordinary accounts from looking into the kernel (agent 1.7.5). |
   | **Install security updates every day** | Debian and Ubuntu do it by themselves; the server is never restarted by it (agent 1.7.5). |

3. Press **Save**. The question lists what changes on which servers. Press **Save** again.

**You should see**, on the server's page under **Security mode**, **On** next to the title, *Turned
on by you just now*, and - as it works - *SSH takes keys only*, **Blocked now** with the addresses,
and how many miners it stopped. Every block and stop is in the server's timeline, and the health
check's risk shows the step taken.

Each protection says whether it is **in force** and when the server last looked. **Not in force** gives the reason and becomes a
risk; what could not be set up is tried again a day later - press **Check now** to try at once; **last look too old** means the server is offline. *Unknown* means its agent is older than 1.7.5.

Below the protections, tick **what the health check tells you of** - all of it unless you change it.

To turn it off: untick it and **Save**. Blocked addresses are let go, and SSH
takes passwords again where its own settings allow them.

> **Good to know:** It never blocks a private address, one that signed in over SSH lately, the
> panel's own, or the one you turned it on from. Only you, signed in in a browser, can turn it on,
> change or turn it off - never a token, an assistant or the bot.

## 5. See what is open

**Security** › **Listening** lists every server's ports. Open a server:

| Column | Says |
|---|---|
| **Program** | Which program holds the port, and its service or container. **Owner unknown** when the server could not tell. |
| **Listens on** | The addresses it listens on. *This server only* cannot be reached by others. |
| **Host's firewall** | Whom the server's own firewall lets in. |
| **From outside** | Whether the port really answered. **Not verified**: nobody could try it. |

The panel tries once a day. **Try from outside** tries now, from the panel or from another of your servers.

**You should see** your protocols' ports as **reachable**, and nothing under *management reachable* that you did not mean to
leave open - SSH, a database, a control page. Close those to others with the **IP allowlist** or at your provider's firewall.

> **Good to know:** UDP ports cannot be tried this way. Behind your provider's address translation only the ports you
> wrote down in the server's settings are tried.

## 6. Set several things up at once

**Audit** › **Limits** › **Servers** › **One-click setup** does four things on the servers you tick, and skips what they have already: BBR + fq, fail2ban,
SSH on a high port, and SSH by keys only. The same is offered when you add a server.

SSH answers on the old port and the new one until the new one is proven. From then on sign in with `ssh -p PORT`.

**You should see** **4 of 4 done** beside each server. If a server says *SSH on two ports* for long, open the new port in your provider's
firewall; or sign in on it yourself and press **It works - finish** on the server's page.

## 7. Let only your own servers in

In its **turtle shell** a server takes SSH only from your other servers: on its page, **Access control** › **Turtle shell** › **Turn on**. Sign in
over one of your other servers (`ssh -J first-server second-server`), and press **Keep it on** within 10 minutes. The panel's **Console** works too. Your users notice nothing.

## What protective steps never do

- **Nothing happens by itself** - unless you turned the security mode on for that server (above),
  and then only what you ticked. Only you, signed in to the panel in a browser, can take a step -
  never an API token, an assistant or the Telegram bot.
- **The server checks again first.** If the process, file, key or account has changed or is gone by
  then, it does nothing and says so.
- **It never locks you out.** **SSH: keys only** is refused unless an account that may sign in has a
  key - make sure one is yours. **Block** never blocks the address you use the panel from, nor one
  that signed in over SSH in the last 90 days.
- **It never touches Rosélune or the system itself**: its own programs and files, root, and the
  system's own services are refused.

## If a server was broken into

The check tells you something is wrong; it cannot know everything an intruder changed. When a risk
looks real - a miner, a key or account you did not add, *ld.so.preload*:

1. Do not mark it expected.
2. **Stop it** for what runs, then remove what brings it back: **Remove this key**, **Lock** the
   accounts, **Turn it off** for services, **Move to quarantine** for scheduled tasks. Change the
   passwords of the accounts that can sign in.
3. **SSH: keys only**, and **Block** the addresses that keep guessing.
4. Not sure you found everything, or the server's own programs were changed? Move people to another
   server (**Edit** › **Access** on their pages), reinstall the server, and add it again.

## If something goes wrong

| What you see | What to do |
|---|---|
| *Health checks need agent 1.0 or later* | **⋯** › **Upgrade agent** on the server. |
| No protective step buttons | The agent is older than 1.3.1 - upgrade it - or nothing can be done about that kind of risk from here. |
| **not done** - *the process is not running any more*, *the file changed since it was found* ... | The server saw something different from what was found, so it did nothing. Look again; a new risk follows if it is still there. |
| **SSH: keys only** is refused | No account that may sign in has an SSH key, or SSH does not read `/etc/ssh/sshd_config.d`. Add your key first. |
| The same harmless thing is flagged on every server | **Expected…** › **On every server**. |
| *The security mode needs agent 1.4 or later* | **⋯** › **Upgrade agent** on the server (nobody is disconnected). |
| **SSH** shows why it does not take keys only | No account that may sign in has a key - add yours (`ssh-copy-id`), then **Save** again. |
| Your own address was blocked from SSH | Open the server's **Console** from the panel, or turn the security mode off; the block ends by itself after an hour. Sign in once from the address you use and it is never blocked again. |
