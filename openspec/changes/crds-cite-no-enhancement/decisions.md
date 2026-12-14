# Decisions

The ledger tool printed this file from questions.yaml. Do not edit it: the next print writes it again.

## Least confident

### Which Go comments lose their citation?

> Every comment in the package api/v1alpha1

**Doubt:** Five of the sixteen comments reach no CRD today, and the repo guide allows a citation in a Go comment, so the owner may want those five left as they are.

### Does the requirement of the docs bundle on plain-text citations change?

> It stays as it is

**Doubt:** A reader of the docs bundle spec may take a scenario with no input from this repo as dead text that should go.

### How does dist/install.yaml lose its citations?

> Generate it again with task controller:installer; the diff then also holds the 13 lines of the earlier change

**Doubt:** Generating dist/install.yaml again brings 13 description lines of an earlier change into this diff, and the owner may prefer to stop tracking the file.

### What happens with the other citations that a user can meet: the help text of one controller flag and a comment in one sample file?

> Change both in this change, and let the check cover the samples and the strings of the command

**Doubt:** The owner's answer names the CRDs only, so the owner may want the help text of the flag and the comment of the sample left out, or in a change of their own.

## Product design

| Decision | Decided | By |
| --- | --- | --- |
| Which files must hold no enhancement citation after the change? | Every generated CRD file that the repo tracks: the four files under config/crd/bases, the generated CUE data of the install module, and dist/install.yaml | agent |
| Which Go comments lose their citation? | Every comment in the package api/v1alpha1 | agent |
| Does the requirement of the docs bundle on plain-text citations change? | It stays as it is | agent |
| What happens with the other citations that a user can meet: the help text of one controller flag and a comment in one sample file? | Change both in this change, and let the check cover the samples and the strings of the command | agent |
| Which type does the pull request title take? | fix, with the scope controller: the controller releases its next beta, and the install module a patch | rule |

### Which files must hold no enhancement citation after the change?

> Every generated CRD file that the repo tracks: the four files under config/crd/bases, the generated CUE data of the install module, and dist/install.yaml

**Why:** Each of the three is a form of the CRDs that a user can apply or read, and each is generated from the same comments.

**Not chosen:**

- Only the four files under config/crd/bases: The install module publishes its own copy, and a user can apply dist/install.yaml from the repo, so two public copies would keep the citations

---

### Which Go comments lose their citation?

> Every comment in the package api/v1alpha1

**Why:** The package is the source of the CRD text, and one rule for the whole package is simple to state and to check by a search.

**Not chosen:**

- Only the comments that reach a generated CRD today: Whether a comment reaches a CRD depends on how the types are nested, so a later move of a type would bring a citation back into a CRD; five comments of the same package would then read differently from the rest

---

### Does the requirement of the docs bundle on plain-text citations change?

> It stays as it is

**Why:** The requirement is still true of the docs project. It only has no input from this repo's CRDs any more.

**Not chosen:**

- It is removed, or loses its scenario: The requirement states a setting of the docs project, and that setting does not change; a removal would say that the behaviour is gone, which is false

---

### What happens with the other citations that a user can meet: the help text of one controller flag and a comment in one sample file?

> Change both in this change, and let the check cover the samples and the strings of the command

**Why:** The parent session decided it as a choice of the agent: the owner's reason covers both texts, and the owner can strike it at the plan review.

**Not chosen:**

- Name them as leads for the owner and change neither: Two texts that reach a user the same way keep their citation, against a rule the repo already has

---

### Which type does the pull request title take?

> fix, with the scope controller: the controller releases its next beta, and the install module a patch

**Why:** The text of the CRDs and of the binary ships, so the type must release. No field, version, validation, flag or default changes, so there is no exclamation mark. The change reaches past the API package, so the scope is the controller.

**Not chosen:**

- docs or chore, which release nothing: The clean CRDs would then reach no user and no pin of the cli until some other change releases

---

### Critical behaviours

No behaviour of this change is marked as critical.

## Architecture design

| Decision | Decided | By |
| --- | --- | --- |
| Where do the tests of the generated CRD files go? | A Go test that reads the tracked generated files from the repo root and runs in task dev:test | agent |
| How does dist/install.yaml lose its citations? | Generate it again with task controller:installer; the diff then also holds the 13 lines of the earlier change | agent |
| Where do the tests of the samples and of the command strings go? | The same Go test as for the generated CRDs: it also reads every file under config/samples, and each string constant of the Go files under cmd that are not test files | agent |

### Where do the tests of the generated CRD files go?

> A Go test that reads the tracked generated files from the repo root and runs in task dev:test

**Why:** The repo already keeps a repo file true with a plain Go test (the test of the reconciler names in the docs project file), and task dev:test runs on every pull request.

**Not chosen:**

- A shell step in the commit check or beside the comment rule check: The commit check holds no check of a generated file today, and the comment rule tool is pinned from another repo and reads only Go and CUE comments

---

### How does dist/install.yaml lose its citations?

> Generate it again with task controller:installer; the diff then also holds the 13 lines of the earlier change

**Why:** A generated file is generated again, never edited by hand, and an earlier change of the API comments did the same.

**Not chosen:**

- Leave it as it is and keep it out of the check: A public file of the repo would keep 11 citations
- Delete the tracked file: Whether the repo should track the file is a decision of its own, and the README names the file

---

### Where do the tests of the samples and of the command strings go?

> The same Go test as for the generated CRDs: it also reads every file under config/samples, and each string constant of the Go files under cmd that are not test files

**Why:** One test with one match covers every place, and it needs no change of the code that runs.

**Not chosen:**

- A test of the command package that lists the registered flags and reads their help texts: The flags are registered inside main, so the test would need a change of the binary's code, and it would read help texts only

## Program design

| Decision | Decided | By |
| --- | --- | --- |
| Where does the test live, and what does it match? | In the package api/v1alpha1, as a plain Go test; it matches the word enhancement followed by white space and four digits, also over a line break, in any letter case, and names the file and the line of each hit | agent |
| Does the change add a library or change a version? | No: the test uses the standard library only | agent |
| What proves that only descriptions change in the CRDs? | The compare of the trial, repeated once on the branch: each CRD file before and after, with every description removed, is equal | agent |
| Does the test also read the Go files of the API package? | Yes: it reads the Go files of the package that are not test files, with the same match | agent |
| How does the test read the strings of the command? | It parses each Go file with the standard library, takes each string expression with the literals of one plus chain joined, and applies the same match; comments are not read | agent |

### Where does the test live, and what does it match?

> In the package api/v1alpha1, as a plain Go test; it matches the word enhancement followed by white space and four digits, also over a line break, in any letter case, and names the file and the line of each hit

**Why:** The API package is where a contributor writes the comment that the test guards, and it has no other test to slow down.

**Not chosen:**

- In internal/controller, beside the test of the reconciler names: That package starts a test API server for its suite, and the CRD text comes from the API package

---

### Does the change add a library or change a version?

> No: the test uses the standard library only

**Why:** Reading files and one regular expression need nothing more.

---

### What proves that only descriptions change in the CRDs?

> The compare of the trial, repeated once on the branch: each CRD file before and after, with every description removed, is equal

**Why:** The trial gave this result with the words cut out; the build repeats it with the final wording.

---

### Does the test also read the Go files of the API package?

> Yes: it reads the Go files of the package that are not test files, with the same match

**Why:** The failure then names the comment itself, and the rule for the package has its own proof.

**Not chosen:**

- No: only the generated files: A contributor who adds a citation and does not regenerate would get the stale-files failure of the drift check first, which does not name the cause

---

### How does the test read the strings of the command?

> It parses each Go file with the standard library, takes each string expression with the literals of one plus chain joined, and applies the same match; comments are not read

**Why:** Only the strings reach a user, and a joined chain is what the user reads.

**Not chosen:**

- It searches the raw text of the files: A raw search also refuses a citation in a comment, which the repo guide allows, and it misses a citation that is split over two literals

## Slices and tests

| Decision | Decided | By |
| --- | --- | --- |
| How is the change cut? | One slice: the test, the comments, the three generated forms, the help text of the flag and the comment of the sample | agent |

### How is the change cut?

> One slice: the test, the comments, the three generated forms, the help text of the flag and the comment of the sample

**Why:** One test reads every place, and each edit is text only.

**Not chosen:**

- Two slices: the CRDs first, the sample and the command strings second: The test would be written in one slice and changed in the next, after it is locked
