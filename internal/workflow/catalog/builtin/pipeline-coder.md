---
name: pipeline-coder
description: Writes the change, with everything a build turn may use.
base: build
---
$ARGUMENTS

Реализуй задачу. Используй file.search_replace для точечных правок, file.write_atomic для новых файлов.
