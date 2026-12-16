import { screen, waitFor } from '@testing-library/react';
import { expect, it } from 'vitest';
import { ReportingPolicySection } from './ReportingPolicySection';
import { mockApi } from '../../test/mockApi';
import { renderWithProviders } from '../../test/render';

const status={server_time:'2026-10-08T12:00:00+03:30',today:'2026-10-08',current_policy:{enabled:false,deadline_minutes:1380,effective_date:''},pending_policy:null,obligations:[],blocked:false,overdue_count:0,on_time_count:0,due_count:0,adherence_pct:null,reminder:null,next_check_at:null};
it('saves a personal deadline and explains the prospective effective date',async()=>{
 const api=mockApi({'GET /students/5/reporting-status':{json:status},'PUT /students/5/reporting-policy':({body})=>{expect(body).toEqual({enabled:true,deadline_minutes:1320});return {json:{...status,pending_policy:{enabled:true,deadline_minutes:1320,effective_date:'2026-10-09'}}};}});
 const {user}=renderWithProviders(<ReportingPolicySection studentId={5} archived={false} />);
 await user.click(await screen.findByRole('checkbox'));
 const time=screen.getByLabelText('آخرین ساعت ارسال گزارش');
 await user.clear(time); await user.type(time,'22:00');
 await user.click(screen.getByRole('button',{name:'ذخیره تنظیمات گزارش'}));
 await waitFor(()=>expect(api.calls.some(c=>c.method==='PUT')).toBe(true));
 await screen.findByText(/از .*گزارش الزامی، ساعت 22:00/);
});
it('requires a reason and selected day before creating a waiver',async()=>{
 const obligation={id:9,plan_id:7,report_date:'2026-10-08',due_at:'2026-10-08T23:00:00+03:30',state:'pending',waiver_reason:null,submitted_at:null};
 const api=mockApi({'GET /students/5/reporting-status':{json:{...status,obligations:[obligation]}},'POST /students/5/reporting-waivers':({body})=>{expect(body).toEqual({obligation_ids:[9],reason:'بیماری'});return {json:{...status,obligations:[{...obligation,state:'waived',waiver_reason:'بیماری'}]}};}});
 const {user}=renderWithProviders(<ReportingPolicySection studentId={5} archived={true} />);
 const button=await screen.findByRole('button',{name:'معاف کردن روزهای انتخاب‌شده'});expect(button).toBeDisabled();
 await user.click(screen.getByRole('checkbox'));await user.type(screen.getByLabelText('دلیل معافیت از گزارش'),'بیماری');await user.click(button);await user.click(screen.getByRole('button',{name:'ثبت معافیت'}));
 await screen.findByText('دلیل معافیت: بیماری');expect(api.calls.filter(c=>c.method==='POST')).toHaveLength(1);
});
