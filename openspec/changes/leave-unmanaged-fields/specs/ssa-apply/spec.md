## ADDED Requirements

### Requirement: An apply leaves the fields alone that an object names
When an object exists and the annotation `opmodel.dev/unmanaged-fields` counts for it, an apply of a ModuleInstance or a ModulePackage SHALL keep the value that each named field has in the cluster, and SHALL apply the rest of the render. What a line names, and whether the annotation of the render or of the live object counts, is the answer of the library (`fieldowner.KeepUnmanaged`). The controller MUST NOT write or remove the annotation where the render does not set it.

#### Scenario: A new version with a field held by hand
- **GIVEN** a ModuleInstance whose Deployment was scaled to 5 and annotated with `.spec.replicas` by `kubectl`
- **WHEN** a new version with another image and 3 replicas is applied
- **THEN** the Deployment has the new image, 5 replicas and the annotation

#### Scenario: Another program holds the field
- **GIVEN** a program that applies `.spec.replicas: 5` and the annotation with a server-side apply
- **WHEN** the controller applied a new version
- **THEN** the next apply of that program, without force, meets no conflict, and the count is 5

#### Scenario: The module names the field
- **WHEN** the module sets the annotation on its Deployment and the count was changed in the cluster
- **THEN** a new version leaves the count as it is

#### Scenario: The annotation goes away
- **GIVEN** the Deployment of the first scenario
- **WHEN** the annotation is removed and a new version is applied
- **THEN** it has 3 replicas

#### Scenario: A ModulePackage
- **WHEN** the package sets the annotation on an object and the named field was changed in the cluster
- **THEN** a new version of the package leaves it as it is

### Requirement: A refusal points to the fields that were kept
When the API server refuses an object as invalid and the apply kept live values in it, the message SHALL say that the object names fields in `opmodel.dev/unmanaged-fields`.

#### Scenario: A port that was changed by hand
- **GIVEN** a Service whose port was changed from 80 to 8080 by hand, and that names the entry of port 8080
- **WHEN** a new version is applied, which brings port 80 under the same name
- **THEN** `ApplyFailed` gives the refusal and names the annotation
- **AND** with `.spec.ports` in the annotation the version is applied and the port stays 8080

### Requirement: The questions before an apply are about the object that is applied
Every question that the controller asks before an apply, also the one about the disks of a StatefulSet, SHALL be about the object with the values that are kept.

#### Scenario: A volume moved by hand
- **GIVEN** a StatefulSet that was moved to another claim by hand and names that field of its volume
- **WHEN** a new version is applied
- **THEN** it is not refused with `DiskRefused`, and the StatefulSet keeps that claim

### Requirement: An object that is made anew gets every value of the render
The controller SHALL create an object that does not exist from the render, also when the render names fields in the annotation. This holds for a deleted object, for one that `spec.rollout.forceConflicts` deletes and creates, and for a replaced Job.

#### Scenario: The object was deleted
- **GIVEN** a Deployment whose count is named by the module and was changed to 5
- **WHEN** it is deleted and created again
- **THEN** it has the 3 replicas of the module

### Requirement: A value written during an apply is not put back
What is applied for an object with named fields SHALL carry the `resourceVersion` of the object whose values it holds. After a conflict the controller SHALL read the object, ask again and apply, at most five times.

#### Scenario: A write between the read and the apply
- **GIVEN** a Deployment that names `.spec.replicas`
- **WHEN** another program changes the count after the controller read the object and before it applies
- **THEN** the count of that program is there after the apply, and the apply succeeded
