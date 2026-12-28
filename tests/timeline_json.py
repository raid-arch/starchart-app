"""Run with Python + Playwright and Chromium. All data stays in a fresh browser context."""
import json
import shutil
from pathlib import Path

from playwright.sync_api import expect, sync_playwright

ROOT = Path(__file__).resolve().parents[1]
PAIR = 'joint:["a","q"]'
SOURCE = {
    'nodes': [{'id':'s','type':'event','title':'Hidden','text':'Private prose','x':0,'y':0,'clues':[]}],
    'links': [],
    'records': [
        {'type':'人物','id':'p','名前':'船長','profile':[{'label':'秘密','value':'Private profile'}]},
        {'type':'人物','id':'q','名前':'助手'},
        {'type':'人物','id':'u','名前':'Unrelated'},
        {'type':'時点','id':'t','日時':'夜','補足':'月明かり'},
        {'type':'時点','id':'t2','日時':'明朝'},
        {'type':'事件','id':'e','事件名':'Private incident','発生':'t'},
        {'type':'行動','id':'a','人物':'p','同行者':['q'],'時点':'t','行動':'入港','事件':'e','シーン':'s',
         '確定度':'仮決定','extraFields':[{'label':'船名','value':'みずほ'}],
         'diagramOffset':{'x':-5,'y':10},'memberOffsets':{PAIR:{'x':15,'y':4}}},
        {'type':'行動','id':'b','人物':'p','時点':'t','行動':'目撃','外見上の人物':'q'},
        {'type':'行動','id':'c','人物':'q','時点':'t2','行動':'報告'},
        {'type':'行動','id':'d','人物':'q','時点':'t2','行動':'Discarded','確定度':'没案'}
    ],
    'timelineLinks':[{'from':PAIR,'to':'b','directed':True,'label':'伝言'}],
    'hiddenTimelineLinks':[{'from':PAIR,'to':'c'}]
}
TARGET = {
    'nodes':SOURCE['nodes'],'links':[],
    'records':[
        {'type':'人物','id':'xx','名前':'船長','profile':[{'label':'秘密','value':'Keep me'}]},
        {'type':'人物','id':'yy','名前':'航海士'},
        {'type':'時点','id':'night','日時':'夜','補足':'元の補足'},
        {'type':'時点','id':'keep','日時':'昼'},
        {'type':'時点','id':'drop','日時':'不要'},
        {'type':'事件','id':'e','事件名':'事件','発生':'keep'},
        {'type':'行動','id':'old','人物':'xx','時点':'night','行動':'既存'},
        {'type':'行動','id':'archive','人物':'xx','時点':'keep','行動':'保管','確定度':'没案'},
        {'type':'関係','id':'rel','人物':'xx','相手':'yy','関係':'恩人'}
    ]
}


def button(page, name):
    return page.get_by_role('button', name=name, exact=True)


def timeline(page):
    page.locator('#notebookBtn').click()
    page.locator('#notebook nav button', has_text='タイムライン').click()


def setup(browser, graph, width):
    page = browser.new_page(viewport={'width':width, 'height':820})
    page.set_default_timeout(4000)
    page.on('pageerror', lambda error: errors.append(str(error)))
    page.route('https://**/*', lambda route: route.abort())
    page.route('http://127.0.0.1:3000/',lambda route:route.fulfill(path=ROOT/'index.html',content_type='text/html'))
    page.goto('http://127.0.0.1:3000/')
    page.evaluate("""graph=>{
        localStorage.setItem('scene-thread-graph-v3:'+localStorage['scene-map-active-project-v1'],JSON.stringify(graph));
    }""",graph)
    page.reload()
    timeline(page)
    return page


def stored(page):
    return page.evaluate("JSON.parse(localStorage['scene-thread-graph-v3:'+localStorage['scene-map-active-project-v1']])")


def transfer(page):
    button(page,'読み込み・書き出し').click()
    return page.locator('.timeline-transfer[open]')


def load(dialog, data):
    dialog.locator('input[type=file]').set_input_files({
        'name':'timeline.json','mimeType':'application/json','buffer':json.dumps(data).encode()
    })


def export(page):
    dialog=transfer(page)
    with page.expect_download() as event:
        button(dialog,'JSONを書き出す').click()
    data=json.loads(event.value.path().read_text())
    button(dialog,'閉じる').click()
    return data


def test(browser):
    source=setup(browser,SOURCE,1250)
    data=export(source)
    assert data['format']=='hoshizu-timeline-v1'
    assert all(word not in json.dumps(data) for word in ['Private','Discarded','Unrelated','nodes','profile'])
    assert data['timelineLinks']==SOURCE['timelineLinks']
    dialog=transfer(source)
    load(dialog,data)
    dialog.locator('select').first.select_option('replace')
    source.once('dialog',lambda d:d.accept())
    button(dialog,'置き換える').click()
    assert export(source)==data
    source.close()

    phone=setup(browser,TARGET,375)
    dialog=transfer(phone)
    for bad in [TARGET,dict(data,records=data['records']*2),dict(data,timelineLinks=[{'from':'missing','to':'a'}])]:
        load(dialog,bad)
        expect(dialog.get_by_role('alert')).not_to_be_empty()
        assert stored(phone)==TARGET
    dialog.locator('summary').click()
    dialog.locator('textarea').fill(json.dumps(data))
    button(dialog,'内容を確認').click()
    dialog.locator('label select').last.select_option('xx')
    expect(button(dialog,'追加する')).to_be_disabled()
    dialog.locator('label select').last.select_option('yy')
    button(dialog,'追加する').click()
    graph=stored(phone)
    assert graph['records'][:len(TARGET['records'])]==TARGET['records']
    assert len(graph['records'])==len(TARGET['records'])+4
    a,b,c=graph['records'][-3:]
    assert a['時点']=='night' and a['人物']=='xx' and a['同行者']==['yy']
    assert not a.get('事件') and not a.get('シーン') and b['外見上の人物']=='yy'
    port='joint:["'+a['id']+'","yy"]'
    assert a['memberOffsets'][port]=={'x':15,'y':4}
    assert a['extraFields'][0]['value']=='みずほ' and a['確定度']=='仮決定'
    assert graph["timelineLinks"]==[{**data["timelineLinks"][0],"from":port,"to":b["id"]}]
    assert graph['timelineLinks'][0]['to']==b['id']
    assert graph['hiddenTimelineLinks']==[{'from':port,'to':c['id']}]
    phone.reload()
    timeline(phone)
    button(phone,'表').click()
    dialog=transfer(phone)
    load(dialog,data)
    dialog.locator('select').first.select_option('replace')
    phone.once('dialog',lambda d:d.dismiss())
    button(dialog,'置き換える').click()
    assert stored(phone)==graph
    phone.once('dialog',lambda d:d.accept())
    button(dialog,'置き換える').click()
    result=stored(phone)
    assert result['nodes']==graph['nodes'] and len(result['timelineLinks'])==1
    records=result['records']
    assert [r['日時'] for r in records if r['type']=='時点']==['夜','明朝','昼']
    assert all(TARGET['records'][i] in records for i in [0,1,3,5,7,8])
    assert not any(r['id']=='old' for r in records)
    assert sum(r['type']=='人物' for r in records)==3
    button(phone,'ノード図').click()
    expect(phone.locator('.flow-entry')).to_have_count(4)
    phone.locator('#closeNotebook').click()
    phone.keyboard.press('Control+z')
    phone.wait_for_timeout(500)
    assert stored(phone)==graph
    phone.close()


if __name__=='__main__':
    errors=[]
    with sync_playwright() as pw:
        browser=pw.chromium.launch(executable_path=shutil.which('chromium'))
        test(browser)
        assert not errors,errors
        browser.close()
    print('Timeline JSON checks passed')
