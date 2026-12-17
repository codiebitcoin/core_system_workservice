import hashlib
import json
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

from delivery import Denied, Project, advance, apply_edits, selected, verify_build


class ProjectTaskTest(unittest.TestCase):
    def test_binding(self):
        cfg = dict(workflow='w', plans={'task': dict(session='s')})
        body = 'task\nrequest'
        trigger = dict(id='e', source='system', type='ChatTaskSubmitted',
                       involved='Session/cored/s', note='routeRecord: title=task\n' + body,
                       dedupKey='chattask:s:' + hashlib.sha256(body.encode()).hexdigest()[:8])
        task = dict(run=1, workflow='w', trigger=trigger)
        self.assertEqual(selected(task, cfg)['request'], body)
        for key, value in [('source', 'human'), ('involved', 'Session/cored/x'),
                           ('note', trigger['note']+'!'), ('dedupKey', '')]:
            with self.assertRaises(Denied):
                selected(dict(task, trigger=dict(trigger, **{key: value})), cfg)

    def test_incident_policy(self):
        note = dict(category='bug', id='f'*32, workflow='workflows/repair', eventType='BugRepairRequested',
                    repository=dict(ref='onedev:project:7', url='https://example.org/demo/app'),
                    group=dict(fields=dict(reason='data-error')))
        trigger = dict(type=note['eventType'], id='evt-one', source='connector', involved='Deployment/test/app',
                       dedupKey='inner-devops:' + note['id'], note=json.dumps(note))
        cfg = dict(workflow='child', parent='repair', server='https://example.org', repository='demo/app',
                   project=7, workload=trigger['involved'], incidents={'data-error': dict(title='app')})
        task = dict(run=2, workflow='child', trigger=trigger)
        self.assertEqual(selected(task, cfg)['case'], note['id'])
        for field, value in [('dedupKey', 'bad'), ('type', 'Other'), ('involved', 'Deployment/test/x'),
                             ('source', 'human'), ('note', json.dumps(dict(note, blocked=True)))]:
            with self.assertRaises(Denied):
                selected(dict(task, trigger=dict(trigger, **{field: value})), cfg)

    def test_literal_only(self):
        for key, old in [('b', 'x'), ('a', 'x'), ('a', ''), ('../a', 'xx')]:
            with self.assertRaises(Denied):
                apply_edits({'a': 'xx'}, [dict(file=key, old=old, new='z')])

    def test_wrong_commit(self):
        r = dict(verified=True, build=dict(projectId=1, refName='refs/heads/b',
                                          commitHash='a', status='SUCCESSFUL', number=1, jobName='ci'))
        verify_build(r, 1, 'b', 'a', 'ci')
        for args in [(2, 'b', 'a', 'ci'), (1, 'b', 'x', 'ci'), (1, 'a', 'a', 'ci'), (1, 'b', 'a', 'x')]:
            with self.assertRaises(Denied):
                verify_build(r, *args)

    def test_git_and_retry(self):
        with tempfile.TemporaryDirectory() as work, patch.object(Project, 'call', return_value=dict(id=1, path='a/b')):
            cfg = dict(server='https://example.org', project=1, repository='a/b', verifyJob='ci', releaseJob='deploy')
            p = Project(Path(work), cfg, 'stub')
            tree = p.git('mktree', text='').strip()
            zero = p.git('commit-tree', tree, '-m', 'initial').strip()
            p.git('read-tree', zero)
            oid = p.git('hash-object', '-w', '--stdin', text='old\n').strip()
            p.git('update-index', '--add', '--cacheinfo', '100644', oid, 'a')
            base = p.git('commit-tree', p.git('write-tree').strip(), '-p', zero, '-m', 'a').strip()
            refs = {'master': base, 'test': base}
            p.fetch = refs.get
            task = dict(step='prepare', trigger=dict(id='e'), run=3)
            plan = dict(files={'a': [[1, 2]]}, goal='goal', title='title', request='request')
            task.update(advance(p, task, plan))
            task.update(step='verify', diff=dict(edits=[dict(file='a', old='bad', new='updated')]))
            self.assertEqual(advance(p, task, plan)['decision'], 'retry')
            task['result']['attempt'] = 3
            self.assertEqual(advance(p, task, plan)['decision'], 'blocked')
            task['result']['attempt'] = 1
            task['diff']['edits'][0]['old'] = 'old'
            def publish(old, sha, branch, job):
                refs[branch] = sha
                return dict(verified=True, build=dict(projectId=1, refName='refs/heads/'+branch,
                                                     commitHash=sha, status='SUCCESSFUL', number=1, jobName=job))
            p.publish = publish
            task.update(advance(p, task, plan))
            self.assertEqual(task['decision'], 'verified')
            self.assertEqual(p.git('show', task['result']['head']+':a'), 'updated\n')
            for step in ('stage', 'promote'):
                task['step'] = step
                task.update(advance(p, task, plan))
                self.assertEqual(task['decision'], 'deployed')
            self.assertEqual(refs['test'], refs['master'])
            self.assertNotEqual(refs['master'], base)


if __name__ == '__main__':
    unittest.main()
