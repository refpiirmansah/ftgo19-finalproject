"""Tes alur API. Butuh database kosong, aplikasi dan fake_midtrans.py sedang jalan. Jalankan dari folder proyek."""
import json, hashlib, subprocess, uuid, os, urllib.request, urllib.error, datetime as dt, re, concurrent.futures as cf
B='http://127.0.0.1:8084'
env=dict(l.strip().split('=',1) for l in open('.env') if '=' in l and not l.startswith('#'))
out=subprocess.check_output(['go','run','./cmd/token'],text=True).split()
tok={out[i][:-1]:out[i+1] for i in range(0,len(out),2)}
RS,ST,AD=tok['HOSPITAL'],tok['VENDOR_STAFF'],tok['VENDOR_ADMIN']
def call(m,path,token=None,body=None,base=B,hdr=None):
    r=urllib.request.Request(base+path,method=m,data=None if body is None else json.dumps(body).encode())
    r.add_header('Content-Type','application/json')
    if token: r.add_header('Authorization','Bearer '+token)
    for k,v in (hdr or {}).items(): r.add_header(k,v)
    try:
        with urllib.request.urlopen(r) as x: raw=x.read(); code=x.status
    except urllib.error.HTTPError as e: raw=e.read(); code=e.code
    try: return code,json.loads(raw)
    except Exception: return code,raw
fails=0
def check(name,res,want,cond=True):
    global fails
    ok=res[0]==want and cond
    fails+=not ok
    print(('OK  ' if ok else 'GAGAL'),name,'->',res[0],'' if ok else res[1])
def notif(oid,amount,key=None):
    g='%d.00'%amount
    sig=hashlib.sha512((oid+'200'+g+(key or env['MIDTRANS_SERVER_KEY'])).encode()).hexdigest()
    return call('POST','/api/v1/payments/notification',body={'order_id':oid,'status_code':'200','gross_amount':g,'signature_key':sig})
def fake(oid,st): call('POST',f'/set/{oid}/{st}',base='http://127.0.0.1:9999',body={})
def sql(q): return subprocess.run(['psql',os.environ.get('PSQL_DSN',env['DB_DSN']),'-At','-c',q],check=True,capture_output=True,text=True).stdout.split()
def inv(cid): return call('GET',f'/api/v1/contracts/{cid}/invoices',AD)[1]['data']
RUN=uuid.uuid4().hex[:8]
def inquiry(n,awal=None): return f'{awal or RUN}-0000-4000-8000-{n:012d}'
def contract(n,start,awal=None): return call('POST','/api/v1/contracts',ST,{'inquiry_id':inquiry(n,awal),'start_date':start})
today=dt.date.today(); old=(today-dt.timedelta(days=45)).isoformat()

check('health',call('GET','/health'),200)
check('swagger',call('GET','/swagger'),200)
check('openapi',call('GET','/openapi.yaml'),200)
check('tanpa token',call('GET','/api/v1/contracts'),401)
check('RS tidak boleh buat kontrak',call('POST','/api/v1/contracts',RS,{'inquiry_id':1,'start_date':old}),403)
r=contract(1,old); check('buat kontrak',r,201); c=r[1]['data']['id']
check('kontrak ganda ditolak',contract(1,old),409)
check('tanggal salah',contract(2,'31-12-2026'),400)
r=call('GET',f'/api/v1/contracts/{c}',RS); check('RS lihat kontraknya',r,200,r[1]['data']['status']=='DRAFT')
check('3 tagihan @1 juta',(200,inv(c)),200,len(inv(c))==3 and {x['amount'] for x in inv(c)}=={1000000})
check('2 jenis alat',(200,0),200,len(call('GET',f'/api/v1/contracts/{c}',RS)[1]['data']['items'])==2)
check('aktifkan',call('PATCH',f'/api/v1/contracts/{c}/activate',ST),200)
check('aktifkan lagi ditolak',call('PATCH',f'/api/v1/contracts/{c}/activate',ST),409)
check('staff tidak boleh undo',call('PATCH',f'/api/v1/contracts/{c}/undo-activate',ST),403)
check('undo aktivasi',call('PATCH',f'/api/v1/contracts/{c}/undo-activate',AD),200)
check('aktifkan ulang',call('PATCH',f'/api/v1/contracts/{c}/activate',ST),200)
check('job: tandai telat',call('POST','/api/v1/internal/jobs/run',hdr={'X-Internal-API-Key':env['INTERNAL_API_KEY']}),200,inv(c)[0]['status']=='OVERDUE')
check('job tanpa kunci',call('POST','/api/v1/internal/jobs/run'),401)
r=call('GET','/api/v1/invoices?status=OVERDUE',AD); check('daftar telat',r,200,len(r[1]['data'])>=1)

i1,i2,i3=[x['id'] for x in inv(c)]
with cf.ThreadPoolExecutor(5) as p: rs=list(p.map(lambda _:call('POST',f'/api/v1/invoices/{i1}/pay-link',RS),range(5)))
codes=sorted(x[0] for x in rs)
h=call('GET',f'/api/v1/invoices/{i1}/transactions',RS)[1]['data']
check('klik bayar 5x barengan = 1 transaksi',(200,codes),200,len(h)==1 and set(codes)<={200,409} and 200 in codes)
r=call('POST',f'/api/v1/invoices/{i1}/pay-link',RS); t=r[1]['data']; check('klik lagi dapat link sama',r,200,t['payment_url']==h[0]['payment_url'])
check('batal ditolak saat sedang dibayar',call('PATCH',f'/api/v1/contracts/{c}/undo-activate',AD),409)
fake(t['order_id'],'settlement')
check('notifikasi palsu ditolak',notif(t['order_id'],t['amount'],'salah'),403)
check('tagihan belum berubah',(200,0),200,inv(c)[0]['status']=='PENDING')
check('notifikasi asli',notif(t['order_id'],t['amount']),200,inv(c)[0]['status']=='PAID')
check('notifikasi dobel aman',notif(t['order_id'],t['amount']),200)
check('notifikasi order tak dikenal',notif('TES-123',1000),200)
r=call('GET',f'/api/v1/invoices/{i1}/receipt',RS); check('struk tagihan lunas',r,200,b'LUNAS' in r[1])
check('bayar tagihan lunas ditolak',call('POST',f'/api/v1/invoices/{i1}/pay-link',RS),409)

t=call('POST',f'/api/v1/invoices/{i2}/pay-link',RS)[1]['data']; fake(t['order_id'],'settlement')
r=call('POST',f'/api/v1/invoices/{i2}/check-status',RS); check('cek status (webhook tidak datang)',r,200,r[1]['data']['status']=='PAID')
t=call('POST',f'/api/v1/invoices/{i3}/pay-link',RS)[1]['data']; fake(t['order_id'],'expire')
r=call('POST',f'/api/v1/invoices/{i3}/check-status',RS); check('link hangus, tagihan bisa dibayar lagi',r,200,r[1]['data']['status'] in('UNPAID','OVERDUE'))
t2=call('POST',f'/api/v1/invoices/{i3}/pay-link',RS)[1]['data']; check('link baru',(200,t2),200,t2['order_id']!=t['order_id'])
check('struk tagihan belum lunas ditolak',call('GET',f'/api/v1/invoices/{i3}/receipt',RS),409)

end=call('GET',f'/api/v1/contracts/{c}',RS)[1]['data']['end_date'][:10]
body={'periods':2,'current_end_date':end}
check('perpanjang',call('POST',f'/api/v1/contracts/{c}/renew',RS,body),200,len(inv(c))==5)
check('perpanjang dobel ditolak',call('POST',f'/api/v1/contracts/{c}/renew',RS,body),409)
check('staff tidak boleh terminate',call('PATCH',f'/api/v1/contracts/{c}/terminate',ST),403)
check('hentikan ditunda selama masih dibayar',call('PATCH',f'/api/v1/contracts/{c}/terminate',AD),409)
fake(t2['order_id'],'expire'); call('POST',f'/api/v1/invoices/{i3}/check-status',RS)
check('terminate',call('PATCH',f'/api/v1/contracts/{c}/terminate',AD),200,[x['status'] for x in inv(c)][-1]=='VOID')

c2=contract(2,today.isoformat())[1]['data']['id']
check('batalkan draft',call('PATCH',f'/api/v1/contracts/{c2}/cancel',ST),200,{x['status'] for x in inv(c2)}=={'VOID'})
c3=contract(3,(today+dt.timedelta(days=3)).isoformat())[1]['data']['id']
check('selesaikan draft ditolak',call('PATCH',f'/api/v1/contracts/{c3}/complete',ST),409)
call('PATCH',f'/api/v1/contracts/{c3}/activate',ST)
check('selesaikan',call('PATCH',f'/api/v1/contracts/{c3}/complete',ST),200)
r=call('POST','/api/v1/internal/jobs/reminders',hdr={'X-Internal-API-Key':env['INTERNAL_API_KEY']}); check('pengingat H-3',r,200,r[1]['data']['sent']>=1)
c4=contract(4,today.isoformat())[1]['data']['id']; j=inv(c4)[1]['id']
call('POST',f'/api/v1/invoices/{j}/pay-link',RS); call('PATCH',f'/api/v1/contracts/{c4}/activate',ST)
check('hentikan ditolak saat tagihan mendatang sedang dibayar',call('PATCH',f'/api/v1/contracts/{c4}/terminate',AD),409)
r=call('GET',f'/api/v1/reports/transactions?from={today}&to={today}&status=PAID',AD); check('laporan',r,200,r[1]['data']['count']==2 and r[1]['data']['total_paid']==2000000)
call('POST','/api/v1/internal/jobs/reminders',hdr={'X-Internal-API-Key':env['INTERNAL_API_KEY']})
r2=call('POST','/api/v1/internal/jobs/reminders',hdr={'X-Internal-API-Key':env['INTERNAL_API_KEY']}); check('pengingat tidak dobel',r2,200,r2[1]['data']['sent']==0)
c5=contract(5,(today-dt.timedelta(days=200)).isoformat())[1]['data']['id']; call('PATCH',f'/api/v1/contracts/{c5}/activate',ST)
r2=call('GET','/api/v1/reports/late-returns',ST); check('daftar telat kembali',r2,200,c5 in [x['id'] for x in r2[1]['data']])
end5=call('GET',f'/api/v1/contracts/{c5}',ST)[1]['data']['end_date'][:10]
check('penunggak tidak boleh perpanjang',call('POST',f'/api/v1/contracts/{c5}/renew',AD,{'periods':1,'current_end_date':end5}),409)
c6=contract(6,today.isoformat())[1]['data']['id']; j6=inv(c6)[0]['id']
p6=call('POST',f'/api/v1/invoices/{j6}/pay-link',RS)[1]['data']; fake(p6['order_id'],'settlement'); notif(p6['order_id'],p6['amount'])
fake(p6['order_id'],'refund'); check('refund dari Midtrans membuka tagihan lagi',notif(p6['order_id'],p6['amount']),200,inv(c6)[0]['status']=='UNPAID')
c7=contract(7,today.isoformat())[1]['data']['id']
sql(f"UPDATE contract_histories SET created_at=created_at - INTERVAL '30 hours' WHERE contract_id='{c7}'")
r7=call('POST','/api/v1/internal/jobs/run',hdr={'X-Internal-API-Key':env['INTERNAL_API_KEY']})
check('lewat 24 jam dibatalkan otomatis',r7,200,call('GET',f'/api/v1/contracts/{c7}',ST)[1]['data']['status']=='CANCELLED')
c8=contract(8,today.isoformat())[1]['data']['id']
sql(f"UPDATE contracts SET stock_reserved=FALSE, created_at=created_at - INTERVAL '20 minutes' WHERE id='{c8}'")
r8=call('POST','/api/v1/internal/jobs/run',hdr={'X-Internal-API-Key':env['INTERNAL_API_KEY']})
check('kontrak setengah jadi dibereskan',r8,200,call('GET',f'/api/v1/contracts/{c8}',ST)[1]['data']['status']=='CANCELLED')
check('inquiry bisa dipakai lagi',contract(8,today.isoformat()),201)
check('pelaku riwayat tercatat',(200,{}),200,set(sql('SELECT DISTINCT source FROM contract_histories'))>={'USER','JOB'})
check('webhook tersimpan',(200,{}),200,int(sql('SELECT COUNT(*) FROM webhook_logs')[0])>0 and 'WEBHOOK' in sql('SELECT DISTINCT source FROM transaction_histories'))
check('staff tidak boleh laporan',call('GET',f'/api/v1/reports/transactions?from={today}&to={today}',ST),403)
check('kontrak tidak ada',call('GET',f'/api/v1/contracts/{uuid.uuid4()}',AD),404)
check('id bukan UUID',call('GET','/api/v1/contracts/1',AD),400)
ry=call('POST','/api/v1/contracts',ST,{'inquiry_id':f'aaaaaaaa-0000-4000-8000-{uuid.uuid4().hex[:12]}','start_date':today.isoformat()})
d=ry[1].get('data',{}); iy=inv(d['id'])
check('kontrak TAHUNAN',ry,201,d['period']=='YEARLY' and len(iy)==12 and {x['amount'] for x in iy}=={7500000} and int(d['end_date'][:4])==today.year+1)
call('PATCH',f"/api/v1/contracts/{d['id']}/activate",ST)
rr=call('POST',f"/api/v1/contracts/{d['id']}/renew",AD,{'periods':1,'current_end_date':d['end_date'][:10]})
check('perpanjang 1 tahun',rr,200,len(inv(d['id']))==24 and {x['amount'] for x in inv(d['id'])}=={7500000})
r=call('GET','/api/v1/contracts?page=1&limit=2',RS); check('daftar + halaman',r,200,len(r[1]['data'])==2)
print('GAGAL:',fails)
raise SystemExit(1 if fails else 0)
