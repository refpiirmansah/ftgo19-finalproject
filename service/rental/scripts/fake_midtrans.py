import json, time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
state = {}
class H(BaseHTTPRequestHandler):
    def log_message(self,*a): pass
    def send(self, code, body):
        b=json.dumps(body).encode(); self.send_response(code); self.send_header('Content-Type','application/json'); self.send_header('Content-Length',str(len(b))); self.end_headers(); self.wfile.write(b)
    def do_POST(self):
        body=json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        if self.path.startswith('/set/'):
            _,_,oid,st=self.path.split('/'); state[oid]['status']=st; return self.send(200,{})
        time.sleep(0.3)
        d=body['transaction_details']; state[d['order_id']]={'amount':d['gross_amount'],'status':None}
        self.send(201,{'redirect_url':'https://pay.test/'+d['order_id']})
    def do_GET(self):
        oid=self.path.split('/')[2]; t=state.get(oid)
        if not t or not t['status']: return self.send(200,{'status_code':'404'})
        self.send(200,{'status_code':'200','transaction_status':t['status'],'gross_amount':'%d.00'%t['amount']})
ThreadingHTTPServer(('127.0.0.1',9999),H).serve_forever()
