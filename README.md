# vibetop

**htop for your AI coding agents.**

See every Claude Code, Codex and Gemini CLI session on your machine in one live terminal view: which agent is working, which one is stuck waiting for your approval, and how many tokens each one is burning.

![vibetop demo](docs/demo.gif)

[Türkçe](#türkçe)

## Why

You run three agents in three terminals. One is stuck on a permission prompt, another has quietly burned $40 in tokens, and the third finished ten minutes ago. You find out by tabbing through every window.

vibetop puts all of them on one screen and sorts the ones waiting for you to the top.

## Features

- **Live session list** for Claude Code, Codex CLI and Gemini CLI, refreshed every second
- **Desktop notification** when an agent starts waiting for your approval (`--notify=false` to turn off)
- **State per session:** `waiting` (a tool call is pending, usually your approval), `working`, `idle`, `finished`
- **Tokens and estimated cost** per session, plus today's total
- **Detail pane:** working directory, pending tool, usage breakdown (input, output, cache read, cache write)
- **Fast:** session files are parsed incrementally, only new bytes are read on each refresh
- **Local and read-only:** vibetop only reads the session files the agents already write. No account, no network, no telemetry.

## Install

```sh
brew install yusufdrymz/tap/vibetop
```

or with Go:

```sh
go install github.com/YusufDrymz/vibetop/cmd/vibetop@latest
```

Prebuilt binaries for macOS, Linux and Windows are on the [releases page](https://github.com/YusufDrymz/vibetop/releases).

## Usage

```sh
vibetop              # sessions active in the last 24 hours
vibetop --since 2h   # narrower window
vibetop --demo       # fake data, try the UI without any agent installed
```

| Key | Action |
| --- | --- |
| `↑` `↓` / `j` `k` | Move |
| `g` / `G` | Top / bottom |
| `f` | Show or hide finished sessions |
| `s` | Cycle sort order |
| `q` | Quit |

## How it works

| Agent | Reads from |
| --- | --- |
| Claude Code | `~/.claude/projects/*/*.jsonl` |
| Codex CLI | `~/.codex/sessions/YYYY/MM/DD/rollout-*.jsonl` |
| Gemini CLI | `~/.gemini/tmp/*/chats/session-*.jsonl` |

State is inferred from the transcript: a tool call without a result for more than a few seconds means the agent is waiting on you; fresh output means it is working; a completed turn means it is idle; 30 minutes of silence means it is finished.

Costs are **estimates** from a built-in price table and may lag behind provider pricing. Models missing from the table show `-`.

## Roadmap

- Jump to the session's terminal
- Daily and weekly cost history

Contributions are welcome. Adding a new agent means implementing one small interface in `internal/agent`.

## License

MIT

---

## Türkçe

**AI coding agent'ların için htop.**

Makinendeki bütün Claude Code, Codex ve Gemini CLI oturumlarını tek bir canlı terminal ekranında gör: hangi agent çalışıyor, hangisi onayını bekliyor, hangisi ne kadar token yakıyor.

### Neden

Üç terminalde üç agent çalıştırıyorsun. Biri izin sorusunda takılı kalmış, diğeri sessizce 40 dolarlık token yakmış, üçüncüsü on dakika önce bitmiş. Bunu ancak bütün pencereleri tek tek gezerek fark ediyorsun.

vibetop hepsini tek ekrana koyar ve seni bekleyenleri en üste taşır.

### Özellikler

- Claude Code, Codex CLI ve Gemini CLI için her saniye yenilenen **canlı oturum listesi**
- Bir agent onayını beklemeye başlayınca **masaüstü bildirimi** (kapatmak için `--notify=false`)
- **Oturum durumu:** `waiting` (bekleyen bir tool çağrısı var, genelde senin onayın), `working`, `idle`, `finished`
- Oturum başına **token ve tahmini maliyet**, ayrıca günün toplamı
- **Ayrıntı paneli:** çalışma dizini, bekleyen tool, kullanım dökümü
- **Hızlı:** dosyalar artımlı okunur, her yenilemede yalnızca yeni eklenen kısım işlenir
- **Yerel ve salt okunur:** yalnızca agent'ların zaten yazdığı oturum dosyalarını okur. Hesap yok, ağ yok, telemetri yok.

### Kurulum

```sh
brew install yusufdrymz/tap/vibetop
# ya da
go install github.com/YusufDrymz/vibetop/cmd/vibetop@latest
```

macOS, Linux ve Windows için hazır binary'ler [releases sayfasında](https://github.com/YusufDrymz/vibetop/releases).

### Kullanım

```sh
vibetop              # son 24 saatte aktif oturumlar
vibetop --since 2h   # daha dar zaman aralığı
vibetop --demo       # sahte veriyle arayüzü dene
```

Maliyetler yerleşik fiyat tablosundan hesaplanan **tahminlerdir**. Tabloda olmayan modeller `-` olarak gösterilir.

### Lisans

MIT
