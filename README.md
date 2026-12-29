# Remote Manager

Run the same SSH command on many servers in parallel and get one readable result: uptime, kernel,
pending reboots, firewall status, package upgrades and more.

## Setup

### 1. Install

Download a binary from the [releases](https://github.com/lazy-ants/remote-manager/releases), or build
it with the Go version listed in `go.mod`:

```bash
git clone git@github.com:lazy-ants/remote-manager.git
cd remote-manager
make build   # creates ./remote-manager
```

To run it in a container instead, see [Docker](#docker).

### 2. List your servers

Create `config.json` in the directory you run the tool from (or pass `--config <path>`):

```json
{
  "instances": [
    { "name": "web1", "connection-string": "deploy@web1.example.com" },
    { "name": "db1", "connection-string": "deploy@db1.example.com:2222" }
  ]
}
```

`connection-string` is `user@host` or `user@host:port`. Write an IPv6 address with a port as
`user@[2001:db8::1]:2222`. Names must be unique.

### 3. Provide your SSH key

Keys loaded in `ssh-agent` are used automatically; this is the way to go for keys with a passphrase.
Unprotected keys in `~/.ssh` can be named in the environment, or in a `.env` or `.env.local` file next
to `config.json`:

```bash
PPK_NAMES=id_ed25519,id_rsa
```

### 4. Check the setup

```bash
remote-manager validate-config
```

![validate](https://user-images.githubusercontent.com/249065/81821063-ba509200-9531-11ea-85eb-ef735ab42f1f.png)

#### Host key verification

Server host keys are verified against `~/.ssh/known_hosts` (or the file in `$SSH_KNOWN_HOSTS` or
`--known-hosts`). Connect to each server once with `ssh` so its key is recorded; a server that is
missing or whose key has changed is refused. `--insecure-skip-host-key-check` disables the check, but
it allows anyone on the network to impersonate your servers, so avoid it outside throwaway setups.

### 5. Run a command

```bash
remote-manager uptime
```

Up to 20 servers are contacted at once (`--concurrency`), each for at most two minutes (`--timeout`).
Servers that fail or time out are listed after the results and do not hold up the others.

## Available commands

### docker-compose-version
Get docker compose version

![docker-compose](https://user-images.githubusercontent.com/249065/81821076-bd4b8280-9531-11ea-8a7f-3f5bbf1418bd.png)


### docker-prune
Prune old docker data

![docker-prune](https://user-images.githubusercontent.com/249065/81821073-bd4b8280-9531-11ea-940d-cff7a7cd0c61.png)

### docker-ps
Show docker process status

![docker-ps](https://user-images.githubusercontent.com/249065/81821072-bcb2ec00-9531-11ea-8fd6-51513f406ab1.png)

### kernel
Get server kernels

![kernel](https://user-images.githubusercontent.com/249065/81821068-bb81bf00-9531-11ea-916a-02daef2b77f4.png)

### ls
Run ls command on all servers

#### Examples
- `ls` lists the home directory with *-lha*
- `ls './ -la'` lists the home directory
- `ls '../ -la'` lists the directory above it
- `ls '/ -la'` lists the root directory

![ls](https://user-images.githubusercontent.com/249065/81821048-b6bd0b00-9531-11ea-93a7-e58422c77b2b.png)

### os
Get server OS

![os](https://user-images.githubusercontent.com/249065/81821066-bb81bf00-9531-11ea-93be-cdd89c1b5f3a.png)

### check-reboot
Checks whether a reboot is required (Debian and Ubuntu).
Use option "--reboot" or "-r" to immediately reboot if required

![reboot](https://user-images.githubusercontent.com/249065/81821065-bae92880-9531-11ea-9b70-59d6d8d941d1.png)

### system-info
- note: [sudo required]
- Get system information

![system-info](https://user-images.githubusercontent.com/249065/81821061-ba509200-9531-11ea-8829-0fb9ca619105.png)

### ufw
- note: [sudo required]
- Get UFW status; `ufw 'status verbose'` runs any other `ufw` subcommand

![system-info](https://user-images.githubusercontent.com/249065/82075698-f116db80-96dc-11ea-8fa4-94960b5fc44e.png)

### upgrade
- note: [sudo required]
- Upgrade server packages

![upgrade](https://user-images.githubusercontent.com/249065/81821055-b91f6500-9531-11ea-8480-722a2cc65fbe.png)

### uptime
Get server uptime

![uptime](https://user-images.githubusercontent.com/249065/81821064-bae92880-9531-11ea-989d-e64e5eff0ac7.png)

### validate-config
Validate server instances config

![validate](https://user-images.githubusercontent.com/249065/81821063-ba509200-9531-11ea-85eb-ef735ab42f1f.png)

### log4j
- note: [sudo required]
- Find `log4j-core` jars on the server

It looks at file names only: a copy packed inside another jar or war is not found.

## FAQ

### Using tags

Add tags to the servers in `config.json`:
```json
{
  "instances": [
    {
      "name": "example.com",
      "connection-string": "user@example1.com",
      "tags": "staging,client1"
    },
    {
      "name": "example.org",
      "connection-string": "otheruser@example2.org",
      "tags": "live,client1"
    },
    {
      "name": "example.net",
      "connection-string": "someotheruser@example3.net",
      "tags": "staging,client3"
    }
  ]
}
```

and run any command only on the servers that have **all** the given tags:

```bash
remote-manager uptime -t client1           # example.com and example.org
remote-manager uptime -t client1,staging   # example.com
```

### Commands that need sudo

The password is sent over the SSH connection to `sudo -S`; nothing has to be configured on the server.
Set it once in the environment or in `.env.local`, if most servers share it:

```bash
SUDO_PASSWORD=...
```

or per server with the `"sudo-password"` key in `config.json`, which takes precedence. Keep both files
out of version control (`.gitignore` covers them here) and readable only by you.

### Docker

`docker-compose.yml` mounts the current directory, `~/.ssh/id_rsa` and `known_hosts`:

```bash
docker compose build
docker compose run --rm remote-manager uptime
```

Without compose:

```bash
docker build -t remote-manager .
docker run -it --rm -v "$PWD":/usr/src/remote-manager -w /usr/src/remote-manager \
  -v ~/.ssh:/root/.ssh:ro -e PPK_NAMES=id_rsa remote-manager uptime
```

An alias saves the typing:

```bash
alias reman='docker run -it --rm -v "$PWD":/usr/src/remote-manager -w /usr/src/remote-manager -v ~/.ssh:/root/.ssh:ro -e PPK_NAMES=id_rsa remote-manager'
```

## Contributing

Remote Manager is an open source project. If you find bugs or have proposal please create [issue](https://github.com/lazy-ants/remote-manager/issues) or Pull Request

## License

MIT © Lazy Ants
