# Instalação do k8scli

Escolha o seu sistema operacional abaixo.

Releases oficiais: https://github.com/1985epma/k8scli/releases

---

## Mac

```bash
brew install 1985epma/k8scli/k8scli
```

---

## Linux

```bash
VERSION=0.1.1   # troque pela release desejada
ARCH=amd64      # ou arm64
BASE="https://github.com/1985epma/k8scli/releases/download/v${VERSION}"

# Debian / Ubuntu
curl -fsSLO "${BASE}/k8scli_${VERSION}_linux_${ARCH}.deb"
sudo dpkg -i "k8scli_${VERSION}_linux_${ARCH}.deb"

# RHEL / Fedora
curl -fsSLO "${BASE}/k8scli_${VERSION}_linux_${ARCH}.rpm"
sudo rpm -i "k8scli_${VERSION}_linux_${ARCH}.rpm"
```

---

## Windows

Baixe nas [releases](https://github.com/1985epma/k8scli/releases):

- **Instalador MSI** (recomendado — já adiciona o `k8scli` ao `PATH`), ou
- **Binário portable** `k8scli_<versao>_windows_amd64.exe`.

---

## Verificar a instalação

```bash
k8scli version
```
