"""Read build receipts through the configured CI service. Never replay rebuilds."""
import base64
from datetime import datetime
import json
import re
from urllib.parse import urlencode
from urllib.request import build_opener, Request, HTTPRedirectHandler

from read_retry import with_read_retry


def instant(value):
    return datetime.fromisoformat(value.replace('Z', '+00:00'))


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


class OneDev:
    def __init__(self, server, token):
        self.server = server
        self.metrics = {}
        self.auth = 'Basic ' + base64.b64encode(('onedev:' + token).encode()).decode()

    def request(self, path, body=None):
        req = Request(self.server + path, headers={'Authorization': self.auth, 'Content-Type': 'application/json'},
                      data=json.dumps(body).encode() if body is not None else None)
        if body is None:
            self.metrics['stage'] = ('log' if req.selector.startswith('/~downloads/') else
                                     'scan' if req.selector.startswith('/~api/builds?') else
                                     'project' if req.selector.startswith('/~api/projects/') else 'build')
        return with_read_retry(req, self._send, metrics=self.metrics)

    def _send(self, req):
        with build_opener(NoRedirect()).open(req, timeout=8) as response:
            if req.data is not None:
                if response.status != 200:
                    raise ValueError('Unconfirmed rebuild')
                return
            if req.selector.startswith('/~downloads/'):
                # Retain only a bounded tail, since compiler logs can be large.
                tail = b''
                while chunk := response.read(262144):
                    tail = tail[-1048576:] + chunk
                return re.sub(r'\x1b\[[0-9;]*[a-zA-Z]', '', tail.decode(errors='replace'))
            return json.load(response)

    def scan(self, query, since, date_field):
        for offset in range(0, 10000, 100):
            page = self.request('/~api/builds?' + urlencode(dict(query=query, count=100, offset=offset)))
            for b in page:
                if instant(b[date_field]) < since:
                    return
                yield b
            if len(page) < 100:
                return
        raise ValueError('Scan incomplete')

    def build(self, identifier):
        return self.request('/~api/builds/%d' % int(identifier))

    def latest(self, b, project):
        def literal(value):
            return '"' + value.replace('\\', '\\\\').replace('"', '\\"') + '"'
        query = '"Project" is ' + literal(project) + ' and "Job" is ' + literal(b['jobName']) + ' order by "Submit Date" desc'
        for row in self.scan(query, instant(b['submitDate']), 'submitDate'):
            if row['refName'] == b['refName'] and row['projectId'] == b['projectId'] and row['jobName'] == b['jobName']:
                return row['id'] == b['id'] and row['submitSequence'] == b['submitSequence'] and row['status'] == 'FAILED'
        return False

    def rebuild(self, b):
        self.request('/~api/job-runs/rebuild', dict(buildId=b['id'], reason='Fio verified infrastructure repair'))
