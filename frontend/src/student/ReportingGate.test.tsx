import { screen, waitFor } from '@testing-library/react';
import { expect, it } from 'vitest';
import { aStudentProfile, aStudentPlan } from '../test/fixtures';
import { mockApi, apiError } from '../test/mockApi';
import { renderStudentApp } from '../test/render';

const obligation={id:9,plan_id:7,report_date:'2026-10-08',due_at:'2026-10-08T23:00:00+03:30',state:'overdue',submitted_at:null,waiver_reason:null};
const status={server_time:'2026-10-09T01:00:00+03:30',today:'2026-10-09',current_policy:{enabled:true,deadline_minutes:1380,effective_date:'2026-10-08'},pending_policy:null,obligations:[obligation],blocked:true,overdue_count:1,on_time_count:0,due_count:1,adherence_pct:0,reminder:null,next_check_at:null};

it('keeps protected queries behind recovery and accepts an honest no-study report',async()=>{
 let submitted=false;
 const api=mockApi({
  'GET /s/me':{json:aStudentProfile()},
  'GET /s/me/reporting-status':()=>({json:submitted?{...status,blocked:false,obligations:[],overdue_count:0}:status}),
  'GET /s/me/report-obligations/9':{json:{obligation,task_revision:'v1',tasks:[],report:null,editable:true}},
  'PUT /s/me/report-obligations/9':({body})=>{expect(body).toMatchObject({activity_kind:'no_study',note:'بیمار بودم'});submitted=true;return {json:{plan_id:7,report_date:'2026-10-08',activity_kind:'no_study',revision:1,note:'بیمار بودم',entries:[],created_at:status.server_time,updated_at:status.server_time}};},
  'GET /s/me/plan':{json:aStudentPlan()},'GET /s/me/reports':{json:{reports:[]}},
 });
 const {user}=renderStudentApp('/me');
 await screen.findByRole('heading',{name:'گزارش‌های منتظر شما'});
 expect(api.calls.some(c=>c.path==='/s/me/plan')).toBe(false);
 await user.selectOptions(await screen.findByLabelText('وضعیت مطالعه'), 'no_study');
 await user.type(screen.getByLabelText('توضیح گزارش'),'بیمار بودم');
 await user.click(screen.getByRole('button',{name:'ثبت گزارش'}));
 expect(await screen.findByRole('dialog')).toHaveTextContent('بیمار بودم');
 await screen.findByRole('button',{name:'تأیید و ارسال'}).then(b=>user.click(b));
 await waitFor(()=>expect(api.calls.some(c=>c.path==='/s/me/plan')).toBe(true));
 await screen.findByText('گزارش ۱۶ مهر ۱۴۰۵ ثبت شد.');
 expect(screen.getByRole('region', { name: 'خلاصهٔ گزارش ثبت‌شده' })).toHaveTextContent('گزارش صادقانهٔ این روز ثبت شده است.');
});

it('checks a committed receipt after a lost write response and keeps its success notice',async()=>{
 let committed=false;
 const saved={plan_id:7,report_date:'2026-10-08',activity_kind:'no_study',revision:1,note:'بیمار بودم',entries:[],created_at:status.server_time,updated_at:status.server_time};
 const api=mockApi({'GET /s/me':{json:aStudentProfile()},'GET /s/me/reporting-status':()=>({json:committed?{...status,blocked:false,overdue_count:0,obligations:[]}:status}),'GET /s/me/report-obligations/9':()=>({json:{obligation,task_revision:'v1',tasks:[],report:committed?saved:null,editable:!committed}}),'PUT /s/me/report-obligations/9':()=>{committed=true;throw new Error('response lost');},'GET /s/me/plan':{json:aStudentPlan()},'GET /s/me/reports':{json:{reports:[saved]}}});
 const {user}=renderStudentApp('/me');await user.selectOptions(await screen.findByLabelText('وضعیت مطالعه'),'no_study');await user.type(screen.getByLabelText('توضیح گزارش'),'بیمار بودم');await user.click(screen.getByRole('button',{name:'ثبت گزارش'}));await user.click(await screen.findByRole('button',{name:'تأیید و ارسال'}));
 await screen.findByText('گزارش ۱۶ مهر ۱۴۰۵ ثبت شد.');expect(api.calls.filter(c=>c.method==='PUT'&&c.path.startsWith('/s/me/report-obligations/'))).toHaveLength(1);
});

it('rechecks reporting status when navigating to another student route',async()=>{
 let blocked=false;
 const api=mockApi({'GET /s/me':{json:aStudentProfile()},'GET /s/me/reporting-status':()=>({json:blocked?status:{...status,blocked:false,obligations:[]}}),'GET /s/me/plan':{json:aStudentPlan()},'GET /s/me/reports':{json:{reports:[]}},'GET /s/me/plans':{json:{plans:[]}},'GET /s/me/report-obligations/9':{json:{obligation,task_revision:'v1',tasks:[],report:null,editable:true}}});
 const {user}=renderStudentApp('/me');await screen.findByRole('heading',{name:'برنامهٔ من'});
 blocked=true;
 await user.click(screen.getByRole('link',{name:'برنامه‌های قبلی'}));
 await screen.findByRole('heading',{name:'گزارش‌های منتظر شما'});
 expect(api.calls.some(c=>c.path==='/s/me/plans')).toBe(false);
});

it('preserves unchanged task values when opening a revised form',async()=>{
 const task={id:100,subject_id:1,subject_name:'ریاضی',title:'مطالعه',task_type:'study',unit:'page'};
 let revision='v1';
 mockApi({'GET /s/me':{json:aStudentProfile()},'GET /s/me/reporting-status':{json:status},'GET /s/me/report-obligations/9':()=>({json:{obligation,task_revision:revision,tasks:revision==='v1'?[task]:[task,{...task,id:101,title:'درس تازه'}],report:null,editable:true}})});
 const {user,queryClient}=renderStudentApp('/me');const field=await screen.findByLabelText('مقدار این روز (صفحه)');await user.clear(field);await user.type(field,'12');
 revision='v2';await queryClient.invalidateQueries({queryKey:['student','obligations',9]});await user.click(await screen.findByRole('button',{name:'باز کردن نسخهٔ تازه'}));
 expect(screen.getAllByLabelText('مقدار این روز (صفحه)')[0]).toHaveValue('12');
});

it('refreshes a future report form when the server calendar day changes',async()=>{
 let tomorrow=false;
 const future={...obligation,report_date:'2026-10-09',due_at:'2026-10-09T00:01:00+03:30',state:'reminder'};
 const task={id:100,subject_id:1,subject_name:'ریاضی',title:'مطالعه',task_type:'study',unit:'page'};
 mockApi({'GET /s/me':{json:aStudentProfile()},'GET /s/me/reporting-status':()=>({json:{...status,blocked:false,today:tomorrow?'2026-10-09':'2026-10-08',server_time:tomorrow?'2026-10-09T00:00:00+03:30':'2026-10-08T23:40:00+03:30',obligations:[future]}}),'GET /s/me/report-obligations/9':()=>({json:{obligation:future,task_revision:'v1',tasks:[task],report:null,editable:tomorrow}})});
 const {queryClient}=renderStudentApp('/me/report/2026-10-09');await screen.findByText('این گزارش قابل ویرایش نیست.');
 tomorrow=true;await queryClient.invalidateQueries({queryKey:['student','reporting-status']});
 await screen.findByRole('button',{name:'ثبت گزارش'});
});

it('does not expose cached protected content when status cannot be checked',async()=>{
 const api=mockApi({'GET /s/me':{json:aStudentProfile()},'GET /s/me/reporting-status':apiError(503,'backend_unavailable')});
 renderStudentApp('/me');
 await screen.findByRole('button',{name:'بررسی دوباره'});
 expect(api.calls.some(c=>c.path==='/s/me/plan')).toBe(false);
});

it('preserves entered values when an overdue gate replaces the normal report page',async()=>{
 let blocked=false;
 const task={id:100,subject_id:1,subject_name:'ریاضی',title:'مطالعه',task_type:'study',unit:'page'};
 mockApi({
  'GET /s/me':{json:aStudentProfile()},
  'GET /s/me/reporting-status':()=>({json:{...status,blocked,obligations:[{...obligation,state:blocked?'overdue':'pending'}]}}),
  'GET /s/me/report-obligations/9':{json:{obligation,task_revision:'v1',tasks:[task],report:null,editable:true}},
 });
 const {user,queryClient}=renderStudentApp('/me/report/2026-10-08');
 const input=await screen.findByLabelText('مقدار این روز (صفحه)');await user.clear(input);await user.type(input,'12');
 blocked=true;await queryClient.invalidateQueries({queryKey:['student','reporting-status']});
 await screen.findByRole('heading',{name:'گزارش‌های منتظر شما'});
 expect(await screen.findByLabelText('مقدار این روز (صفحه)')).toHaveValue('12');
});

