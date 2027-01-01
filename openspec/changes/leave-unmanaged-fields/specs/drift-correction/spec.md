## ADDED Requirements

### Requirement: Undo leaves the fields alone that an object names
With `Undo`, a field that `opmodel.dev/unmanaged-fields` names MUST NOT be put back or removed, whoever set the annotation, and the other fields of the object SHALL go back. When the annotation goes away, the value of the module SHALL come back within seconds. Where the render sets the annotation, an edit of the annotation itself goes back.

#### Scenario: Named after a fight
- **GIVEN** a Deployment whose count another program set to 5 again and again
- **WHEN** the annotation with `.spec.replicas` is set with `kubectl`
- **THEN** the count stays 5, and `Drifted` is `False`

#### Scenario: Another field of the object
- **WHEN** the image of that Deployment is changed by hand
- **THEN** the image goes back and the count stays 5

#### Scenario: An added variable
- **WHEN** a variable that was added with `kubectl` is named
- **THEN** it stays

#### Scenario: The annotation goes away
- **WHEN** the annotation is removed
- **THEN** the count of the module comes back within 5 seconds

#### Scenario: The module sets the annotation
- **WHEN** the annotation of the render is removed by hand
- **THEN** it comes back, and the named field keeps its value

### Requirement: Drifted names what is left alone
With `Report` or `Undo`, the message of `Drifted` SHALL name each object with the fields that are left alone and differ from the render, and the lines of the annotation that name no field. It MUST NOT contain a value.

#### Scenario: In order but for a named field
- **WHEN** only the named count differs
- **THEN** `Drifted` is `False` with reason `InSync` and its message names the Deployment and `.spec.replicas`

#### Scenario: A typing error
- **WHEN** the annotation holds `.spec.replica` and `.spec.replicas`
- **THEN** the second line counts, and the message names the first

### Requirement: A refused undo names the invalid field
When the API server refuses an undo as invalid, `Drifted` SHALL name the fields that the API server calls invalid, and MUST NOT quote its message. A conflict with a write of another program MUST NOT count as a try.

#### Scenario: A named field that is required and missing
- **GIVEN** an object whose live copy lacks a field that Kubernetes requires with the render, and that names this field
- **WHEN** an undo of it is refused
- **THEN** `Drifted` is `True` and names the field that is required

### Requirement: Naming a field is seen at once
A change of `opmodel.dev/unmanaged-fields` on an object SHALL be looked at within seconds, also while its next undo waits and after the controller gave in. When the object is then as it should be, the undos before SHALL be forgotten.

#### Scenario: The annotation goes away after a fight
- **GIVEN** an object whose field was put back several times and then named
- **WHEN** the annotation is removed
- **THEN** the value of the module comes back within 5 seconds
