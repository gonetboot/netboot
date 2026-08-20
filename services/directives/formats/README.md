# What an installation file of each format can say

Each file here is one format: what a file of it can say, in the order a file is kept in. The
pages are drawn from it, and it is compiled into the binary. A directive is one thing that a
file can say. To add one, put it in the list where it reads best in a file, because that is
where it goes into one: after the nearest that is listed before it.

- **section** is the part of a file that it belongs to, one of those above the list.
- **insert** is the text. It is a template of its own, written with `<< >>` and `<% %>`,
  because `{{ }}` and `{% %}` belong to the file: `<< size >>` is answered by whoever puts the
  directive in, now, and `{{ disk }}` by the machine that is installed, later. Write it with
  nothing to its left and two blanks a step. A tag has a line to itself, or an empty line after
  it if it ends one, because it takes the line break with it. A condition or a loop that is round
  its lines is a part of it, and goes in and out with them. Names that somebody types with blanks
  or commas between them come out as the format wants them by `words`, `commas` or `lines`, as in
  `<< services | commas >>`.
- **fields** are what to ask whoever puts it in: `text`, `boolean` or `choice`. Most need none.
  Where a variable of the machine says the same, the default is that variable, so that a setting
  nobody has changed still goes by what is set for the machine.
- **path** is where it goes in a format in which things are inside of others: the names from the
  outside in, with a `/` between them. What a file does not have of it is made. In XML a name may
  say which it is, as in `settings[pass=specialize]`, and in JSON `users[]` is a list. The lines
  of a preseed and of a kickstart have no path.
- **also_in** are other paths where the installer reads it too. It is not put there.
- **also** is what else it says in other places, each with a path and an insert of its own.
- **match** is a regular expression for what it puts in, from its first letter to its last. It is
  only needed where the first name in the insert is not enough to tell it from the others, or
  where a file can say the same in another way.
- **instead_of** is the one that it is the alternative to. A file has one or the other.
- **repeatable** is one that is added each time, and never replaced.
- **required** is one that the installer stops without, or stops to ask about.

About the format as a whole there is its **syntax** (`debconf`, `kickstart`, `yaml`, `xml` or
`json`), and what there is of these: the **prologue** that an empty file begins with, the
attributes that **elements** are made with, what has an **order** whatever is in it, the commands
that a file may have **several** of, the names that are **known** in a place where the installer
knows no others, the lines that are **refused** because an installer stops at them, and the
**skeleton** of a new file. That is a template in `skeletons/`, with the fields to ask, or a list
of directives. A format without one begins as its file in the library.

The tests put each directive into an empty file and into all that we have to begin with, twice,
fill all of them in for a machine, and read what comes out. That does not say what an installer
makes of it. `WORKBENCH_FILES=<folder> go test ./services/library -run TestWhatIsPutIntoAFile`
writes them all into a folder, for the tools that the makers of the installers have for that.
`make conformance RUN=TestReaders` has those look at them.
