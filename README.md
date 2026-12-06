# 9ofm
[![Go Report Card](https://goreportcard.com/badge/github.com/mushkevych/9ofm)](https://goreportcard.com/report/github.com/mushkevych/9ofm)
[![Pipeline Status](https://circleci.com/gh/mushkevych/9ofm.svg?style=svg)](https://circleci.com/gh/mushkevych/9ofm)

**An orthodox file manager for 9front/plan9**

To start up
```bash
9ofm [-a path] [-b path] [starting_path]
```

Both panes start at `/` by default. A positional path sets both panes, and
`-a` and `-b` override the left and right panes respectively.

On 9front, use paths visible under `/` in your current namespace. To browse a
device tree by its `#` name, bind it to a directory first and open that directory.

## Installation

**macOS on Apple Silicon**

From the repository checkout, build with Go 1.26 or later.

```bash
go build -o bin/darwin/arm64/9ofm .
./bin/darwin/arm64/9ofm
```

**Ubuntu/Debian**
```bash
wget https://github.com/mushkevych/9ofm/releases/download/
```


**9Front**
```rc
vt -xbr 9ofm
```