# What an installation file of each format can say

Each file here is one format: what a file of it can say, in the order a file is kept in. The
pages are drawn from it, and it is compiled into the binary. A directive is one thing that a
file can say. To add one, put it in the list where it reads best in a file, because that is
where it goes into one: after the nearest that is listed before it.

- **label** is what the pages call it, in as few words as whoever has never seen such a file
  understands. **description** is all else there is to know. The names of variables stand in it
  with an underscore, or between backticks, so that they can be pressed.
- **hint** is what is as good as said by it, for right under its name. It is for what somebody
  would not think of.
- **section** is the part of a file that it belongs to, one of those above the list.
- **insert** is the text. It is a template of its own, written with `<< >>` and `<% %>`,
  because `{{ }}` and `{% %}` belong to the file: `<< size >>` is answered by whoever puts the
  directive in, now, and `{{ disk }}` by the machine that is installed, later. Write it with
  nothing to its left and two blanks a step. A tag has a line to itself, or an empty line after
  it if it ends one, because it takes the line break with it. A condition or a loop that is round
  its lines is a part of it, and goes in and out with them. One without an insert is only known
  where a file has it, and is not offered.
- **fields** are what to ask whoever puts it in. Most need none. See below.
- **ways** are how else a file may say the same, each with an insert of its own, and with one for
  each of `also` if there are any. `given` are the answers that a way says without a word, `needs`
  is a text that has to be in the file, and `called` other names for what the insert says, instead
  of an insert.
- **with** are the names of more lines that belong to it where a file has them, though it does not
  write them. They go when it goes.
- **path** is where it goes in a format in which things are inside of others: the names from the
  outside in, with a `/` between them. What a file does not have of it is made. In XML a name may
  say which it is, as in `settings[pass=specialize]`, and in JSON `users[]` is a list. The lines
  of a preseed and of a kickstart have no path.
- **also_in** are other paths where the installer reads it too. It is not put there.
- **also** is what else it says in other places, each with a path and an insert of its own. One
  that `stays` is left in the file when the directive is taken out, because something else may want
  it as well, such as a package.
- **match** is a regular expression for what it puts in, from its first letter to its last. It is
  only needed where the first name in the insert is not enough to tell it from the others, or
  where a file can say the same in another way.
- **instead_of** is the one that it is the alternative to. A file has one or the other, and the
  pages ask for both with one **question**, which stands with the first of them.
- **repeatable** is one that is added each time, and never replaced.
- **required** is one that the installer stops without, or stops to ask about. **unless** is a regular
  expression for what else a file can say that makes up for it: nobody is asked for the password of
  a root who may not sign in.

A file is read back with the same inserts. What a directive says is compared with what a file has,
and where a field stands in the insert, the file has its answer. Blanks, comments and empty lines do
not matter, nor does the order of a command's options in a kickstart. So a setting is changed where
it stands, and somebody's own notes beside it stay. What a file says in no way that is written here
is shown as it is.

## What to ask

A field has a **name**, a **label**, a **default**, and a **type**:

- `text` is one line, and `boolean` is yes or no.
- `choice` is one of its **options**, with **names** for those that do not say what they are, and what
  each **says** where that is worth a line.
- `words` are the names in a list, such as packages. Somebody may type them with blanks or commas
  between them. They come out as the format wants them by `words`, `commas`, `flow` or `lines`, as in
  `<< services | commas >>`, or one by one by `each`.
- `arguments` are the same, but a comma is a part of one, as in `console=ttyS0,115200n8`.
- `snippets` are the lines of a script, among them the snippets that it includes.

Where a variable of the machine says the same, the default is that variable, so that a setting
nobody has changed still goes by what is set for the machine: `{{ timezone | default("UTC") }}`. The
pages ask for that in words. **own** is the same for a field whose default does not say it.

What there is to say about a field is its **help**, a number has a **unit**, and **empty** is what it
means to leave it empty. One with a default can only be left empty if it is **optional**. **when** has
the answers to other fields with which it is asked at all, and a **shared** one is one answer with
those of the same name in other directives.

## The format as a whole

There is its **syntax** (`debconf`, `kickstart`, `yaml`, `xml` or `json`), and what there is of
these: the **prologue** that an empty file begins with, the attributes that **elements** are made
with, what has an **order** whatever is in it, the commands that a file may have **several** of, the
names that are **known** in a place where the installer knows no others, the lines that are
**refused** because an installer stops at them, and the **skeleton** of a new file. That is a
template in `skeletons/`, with the fields to ask, or a list of directives. A format without one
begins as its file in the library. A line that is refused is put right by taking it out if it is
**needless**, and by its directive with the usual answers if it says **reset**.

## How it is tested

The tests put each directive into an empty file and into all that we have to begin with, twice,
fill all of them in for a machine, and read what comes out. They answer every field in every way,
find the answers in the file again, change them and take them out. That does not say what an installer
makes of it. `WORKBENCH_FILES=<folder> go test ./services/library -run TestWhatIsPutIntoAFile`
writes them all into a folder, for the tools that the makers of the installers have for that.
`make conformance RUN=TestReaders` has those look at them.
