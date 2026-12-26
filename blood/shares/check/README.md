# shares/check

Compares `uploads` and `shares` with today's Go code on real folders, and feeds broken data to their readers. The product has none of this. Run it from `blood/`, and only where nothing but its own folder can be written, because it runs the code that deletes.

```
python3 shares/check/build.py OUT                          # today's side, OUT/side
blood build shares.check.main --release -o OUT/check       # this side
python3 shares/check/side.py OUT/side OUT/check FOLDER SEED turns twins index uploads records text socket lost lines waits stops cuts
PICTURES=… python3 shares/check/side.py … pictures thumbs  # a folder of pictures
DISKS=… python3 shares/check/side.py … full                # two small disks, DISKS/a and DISKS/b
python3 shares/check/idle.py PROGRAM FOLDER PORT           # `shepherdr ticket list` beside 150 connections that say nothing

blood build shares.check.main --release --asan -o OUT/check-asan
OUT/check-asan fuzz SECONDS SEED FOLDER                    # FOLDER has good data, named after its reader
```

Each part takes 15 seconds, `pictures` and `waits` about 50. FOLDER must be new, and its files stay. Small disks can be made without root: `bwrap --size 1048576 --tmpfs DISKS/a …`.

A seed for the fuzzer is named `index-…`, `records-…`, `marker-…`, `line-…`, `flags-…`, `stat-…`, `name-…`, `limit-…`, `text-…` or `picture-…`.
