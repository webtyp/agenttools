# Tests

| Test | Rule |
|---|---|
| [TestFor_SchemaIsFlatFieldsWithRules](../tests/tool_test.go) | the schema shows the editable fields flat, with length, characters and required; never id, server-only fields or `records` |
| [TestFor_UpdateAndDeleteAskWhich](../tests/tool_test.go) | update and delete require `which`; delete in AgentAsksFirst asks first; read is read-only |
| [TestFor_RefusesWhatIsNotOffered](../tests/tool_test.go) | an action not offered, or a field whose table no module serves, fails at For |
| [TestRun_UpdateFindsRecordAndColorByName](../tests/tool_test.go) | names become ids (which, a value of another table) and only the given fields are updated |
| [TestRun_SeveralMatchesChangeNothing](../tests/tool_test.go) | several matches answer with the candidates and change nothing; an exact name among them is used |
| [TestRun_NoMatchChangesNothing](../tests/tool_test.go) | no match changes nothing |
| [TestRun_CreateSendsRecords](../tests/tool_test.go) | create sends `{records:[…]}` |
| [TestRun_ReadReturnsVisibleFields](../tests/tool_test.go) | read answers only the fields an agent can see |
| [TestRun_ReadNamesValuesOfAnotherTable](../tests/tool_test.go) | read answers a value of another table by its record's name (D18), reading each record once |
| [TestRun_NoPermissionIsSaidPlainly](../tests/tool_test.go) | a refusal for lack of permission (model.ErrorForbidden) reaches the agent in plain words naming the action, never as a status code |
