"""P1 local-only demo scenario, ownership and idempotency."""
from registration_mailbox import register as verified_registration
import os, json, urllib.request, urllib.error, uuid, time

def call(path,token=None,body=None):
 headers={'Content-Type':'application/json','X-Saya-Client':'native'}
 if token:headers['Authorization']='Bearer '+token
 request=urllib.request.Request(os.environ.get('SAYA_API_BASE','http://localhost:8080')+'/api/v1'+path,data=None if body is None else json.dumps(body).encode(),headers=headers)
 try:
  with urllib.request.urlopen(request,timeout=15)as response:return response.status,json.loads(response.read()or b'{}')
 except urllib.error.HTTPError as error:return error.code,{}
def register():
 status,data=verified_registration(lambda path, data: call(path,body=data),{'email':str(uuid.uuid4())+'@example.test','password':'demo-password-with-entropy'})
 assert status==201,status
 return data['access_token']
token=register();other=register()
code,survey=call('/surveys/current',token);assert code==200,code
body={'questionnaire_id':survey['id'],'version':survey['version'],'answers':{'immediate_threat':True,'information_requested':True},'consent':True,'external_llm_consent':False,'idempotency_key':str(uuid.uuid4())}
assert call('/surveys/submissions',token,dict(body,consent=False))[0]==400
code,operation=call('/surveys/submissions',token,body);assert code==202,code
code,repeat=call('/surveys/submissions',token,body);assert code==202 and repeat['id']==operation['id']
assert call('/surveys/submissions',token,dict(body,answers={'immediate_threat':False,'information_requested':True}))[0]==400
assert call('/assessments/'+operation['id'],other)[0]==404
for i in range(60):
 code,result=call('/assessments/'+operation['id'],token);assert code==200,code
 if result['status']!='pending':break
 time.sleep(1)
assert result['status']=='completed',result
assert result['provider']=='demonstration-mock',result
assert result['immediate_threat_reported'] is True
assert len(result['recommendations'])>=2
print('PASS survey consent, persisted submission, idempotency/conflict, ownership, async RabbitMQ/AI, deterministic rule, completed result')
weekly={'questionnaire_id':'saya-week','version':2,'ratings':{'housing':0},'needs':['jobs'],'answers':{'immediate_threat':True,'unsafe_at_home':True},'consent':True,'external_llm_consent':False,'idempotency_key':str(uuid.uuid4())}
assert call('/surveys/submissions',token,dict(weekly,answers={'unknown':True}))[0]==400
code,operation=call('/surveys/submissions',token,weekly);assert code==202,code
code,result=call('/assessments/'+operation['id'],token);assert code==200,code
assert result['status']=='completed' and result['provider']=='self-report',result
assert result['directions']==['emergency','safety','housing','jobs'],result
assert call('/assessments/'+operation['id'],other)[0]==404
print('PASS weekly self-assessment is complete on the first read and puts safety first')
code,interview=call('/surveys/interview',token);assert code==200 and interview['version']==2,code
code,interview=call('/surveys/interview?version=3',token);assert code==200 and interview['version']==3 and len(interview['questions'][0]['scale'])==5
assert call('/surveys/interview?version=9',token)[0]==400
detailed={'questionnaire_id':'saya-week','version':3,'ratings':{'housing':3,'work':1},'urgency':{'housing':'today'},'support':{'housing':False},'priority':'work','answers':{},'consent':True,'external_llm_consent':False,'idempotency_key':str(uuid.uuid4())}
assert call('/surveys/submissions',token,dict(detailed,version=2))[0]==400
code,operation=call('/surveys/submissions',token,detailed);assert code==202,code
code,result=call('/assessments/'+operation['id'],token);assert code==200 and result['version']==3 and result['percentage'] is None,result
first=result['needs'][0];assert (first['topic'],first['level'],first['direction'])==('housing','now','housing') and len(first['reasons'])==2 and first['first_step'],first
code,history=call('/weekly/history',token);assert code==200 and history['entries'][0]['needs'][0]['topic']=='housing',history
print('PASS interview version 3 is opt-in, grades each need and explains it; version 2 stays default')
outcomes='/assessments/'+operation['id']+'/outcomes'
assert call(outcomes,None,{'topic':'housing','outcome':'helped'})[0]==401
assert call(outcomes,other,{'topic':'housing','outcome':'helped'})[0]==404
for wrong in({'topic':'housing','outcome':'great'},{'topic':'safety','outcome':'helped'},{'topic':'daily','outcome':'helped'},{'topic':'housing'}):assert call(outcomes,token,wrong)[0]==400,wrong
for outcome in('no_help',''):
 assert call(outcomes,token,{'topic':'housing','outcome':outcome})[0]==204
 code,result=call('/assessments/'+operation['id'],token);assert code==200 and result['needs'][0]['outcome']==outcome,result
code,history=call('/weekly/history',token);assert history['next_due']-history['entries'][0]['completed_at']in(259200,259201),history
print('PASS a new urgent need brings the next questionnaire closer and only its owner reports the outcome')
signals='/surveys/interview/signals';text={'responses':{'housing':'Неделя обычная, но завтра суд.'}}
assert call('/surveys/interview/assistant')[0]==401 and call(signals,None,dict(text,consent=True))[0]==401
code,assistant=call('/surveys/interview/assistant',token);assert code==200 and set(assistant)=={'focus','signals'},assistant
assert call(signals,token,dict(text,consent=False))[0]==400 and call(signals,token,{'responses':{'other':'x'},'consent':True})[0]==400
if not assistant['signals']:assert call(signals,token,dict(text,consent=True))[0]==503
print('PASS text analysis requires login and consent and is off unless the server enables it')
catalogue='/support/organizations'
code,found=call(catalogue+'?kind=housing&city=astana');assert code==200 and found['items'] and all(v['city']in('astana','')and v['source']and'hidden'not in v for v in found['items']),found
assert call(catalogue+'?kind=other')[0]==400 and call(catalogue+'?kind=jobs&city=paris')[0]==400
assert call(catalogue+'/review')[0]==401 and call(catalogue+'/review',token)[0]==403 and call(catalogue+'/line-1414/hide',token,{})[0]==403
print('PASS public catalogue lists sourced contacts by city and only a moderator can change it')
other_id=call('/surveys/submissions',other,dict(weekly,idempotency_key=str(uuid.uuid4())))[1]['id'];assert call('/assessments/'+other_id,other)[0]==200
for path in('/assessments/'+operation['id']+'/delete','/surveys/delete','/users/me/delete'):assert call(path,None,{'password':'x'})[0]==401,path
assert call('/users/me/export')[0]==401
code,data=call('/users/me/export',token);assert code==200 and len(data['surveys'])==3 and len(data['assessments']['results'])==3 and data['account']['phone'],data
assert operation['id']in{v['id']for v in data['surveys']}and token not in json.dumps(data)
assert call('/assessments/'+operation['id']+'/delete',other,{})[0]==204 and call('/assessments/'+operation['id'],token)[0]==200
for i in range(2):assert call('/assessments/'+operation['id']+'/delete',token,{})[0]==204
assert call('/assessments/'+operation['id'],token)[0]==404
code,history=call('/weekly/history',token);assert operation['id']not in{v['id']for v in history['entries']}and history['next_due']>0,history
assert call('/surveys/delete',token,{})[0]==204
code,data=call('/users/me/export',token);assert not data['surveys']and not data['assessments']['results']and data['account'],data
assert call('/users/me/delete',other,{'password':'wrong'})[0]==403 and call('/users/me',other)[0]==200
assert call('/users/me/delete',other,{'password':'demo-password-with-entropy'})[0]==204
assert call('/users/me',other)[0]==404 and call('/users/me/export',other)[0]==404
for i in range(30):
 code,history=call('/weekly/history',other)
 if code==200 and not history['entries']:break
 time.sleep(1)
assert not history['entries']and call('/assessments/'+other_id,other)[0]==404,history
print('PASS only the owner exports and deletes surveys and the account; other services are erased too')
