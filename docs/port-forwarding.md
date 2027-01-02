# Port forwarding

A forward sends network traffic through an SSH connection. Use it to reach something that is not open to the internet.

## Which type?

| You want to | Type |
|---|---|
| Open a service behind your server on your own computer | **Local** |
| Let the server reach something on your computer | **Remote** |
| Send your browser's traffic through the server | **Dynamic** (SOCKS5) |

## Example: open a database

Your server runs PostgreSQL on port 5432, which only the server itself can reach.

1. Under **Port forwarding**, press **Add forward** and choose the host.
2. Type: **Local**. Listen address: `127.0.0.1`. Listen port: `5432`.
3. Destination: `127.0.0.1`, port `5432`. This is **as seen from the server**.
4. Press **Add forward**, then **Start**.
5. Point your database program at `127.0.0.1:5432` on your own computer.

If port 5432 is already in use on your computer, choose another listen port, such as 15432.

## Example: browse through a server

1. Add a forward of the type **Dynamic**, with listen port `1080`, and start it.
2. In your browser's proxy settings, enter SOCKS5, host `127.0.0.1`, port `1080`.

## Start with the connection

Tick **Start automatically** to start a forward whenever you open a terminal to that host.

## Keep it private

Leave the listen address at `127.0.0.1`. With `0.0.0.0`, **every device on your network** can use the forward.

For **Remote** forwards, most servers only listen on their own `127.0.0.1` unless the administrator allows more
(`GatewayPorts`).

---

← [Vault and keys](vault-and-keys.md) · [All guides](README.md) · [Backup and updates](backup-and-updates.md) →
