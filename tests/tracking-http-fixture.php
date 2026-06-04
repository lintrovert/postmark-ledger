<?php
function tracking_http(string $url,array $headers,?string $body): array {
    $root=dirname(__DIR__,2);
    file_put_contents($root.'/tracking-calls','called'.PHP_EOL,FILE_APPEND);
    if (is_file($root.'/tracking-fail')) throw new RuntimeException('fixture provider unavailable');
    $event='测试轨迹';
    if (str_starts_with($url,'https://api.17track.net/')) {
        $item=json_decode($body,true)[0];
        return ['code'=>0,'data'=>['accepted'=>[['number'=>$item['number'],'track_info'=>['latest_status'=>['status'=>'InTransit'],'tracking'=>['providers'=>[['events'=>[['description'=>$event]]]]]]]]]];
    }
    if (str_starts_with($url,'https://api.51tracking.com/')) {
        return ['meta'=>['code'=>200],'data'=>['tracking_number'=>basename($url),'status'=>'transit','origin_info'=>['trackinfo'=>[['StatusDescription'=>$event]]]]];
    }
    parse_str($body,$form);
    if ($url!=='https://poll.kuaidi100.com/poll/query.do' || $form['sign']!==strtoupper(md5($form['param'].'fixture-only-tracking-key'.'fixture-customer'))) throw new RuntimeException('invalid signed request');
    return ['status'=>'200','state'=>'0','data'=>[['context'=>$event]]];
}
