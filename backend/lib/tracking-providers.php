<?php
declare(strict_types=1);
require_once __DIR__.'/tracking-carriers.php';

require_once __DIR__.'/tracking-http.php';

function tracking_rejection(string $provider,array $reply): RuntimeException {
    $code=(int)($reply['meta']['code']??$reply['returnCode']??$reply['status']??$reply['code']??0);
    $message=$reply['data']['rejected'][0]['error']['message']??$reply['meta']['message']??$reply['message']??'';
    $message=is_string($message)?$message:'';
    // Store a short category only. Raw provider messages can echo credentials or parcel numbers.
    $reason=match(true) {
        $provider==='51tracking' && $code===4021, (bool)preg_match('/quota|insufficient|余额|额度/i',$message)=>'quota',
        $provider==='kuaidi100' && in_array($code,[503,600,601],true), (bool)preg_match('/unauthori|api.?key|token|签名|授权/i',$message)=>'credentials',
        $code===429, (bool)preg_match('/rate limit|frequency|频率/i',$message)=>'rate',
        $provider==='51tracking' && in_array($code,[4014,4015,4032],true), $provider==='kuaidi100' && $code===408=>'number',
        $provider==='kuaidi100' && $code===500=>'no_trace',
        default=>'provider'
    };
    return new RuntimeException($reason);
}

function tracking_lookup(string $provider,array $secret,string $carrier,string $number,?callable $http=null): array {
    $http??='tracking_http';
    [, $code17,$code51,$code100]=tracking_carriers()[$carrier];
    $events=[];
    $add=static function($time,$description,$location='') use (&$events): void {
        if (!is_string($description) || trim($description)==='') return;
        $event=['time'=>is_string($time)?mb_substr($time,0,64):'','description'=>mb_substr($description,0,800),'location'=>is_string($location)?mb_substr($location,0,160):''];
        $events[hash('sha256',serialize($event))]=$event;
    };
    $pending=['status'=>'等待物流商回传','events'=>[],'delivered'=>false];
    $headers=['Content-Type: application/json'];
    if ($provider==='17track') {
        $base='https://api.17track.net/track/v2.4/';
        $headers[]='17token: '.$secret['key'];
        $body=json_encode([['number'=>$number,'carrier'=>$code17]],JSON_THROW_ON_ERROR);
        $reply=$http($base.'gettrackinfo',$headers,$body);
        $item=$reply['data']['accepted'][0]??null;
        if (($reply['data']['rejected'][0]['error']['code']??0)==-18019902) {
            $reg=$http($base.'register',$headers,$body);
            if (!empty($reg['data']['accepted']) || ($reg['data']['rejected'][0]['error']['code']??0)==-18019901) return $pending;
            throw tracking_rejection($provider,$reg);
        }
        if (($reply['code']??-1)!=0 || !is_array($item) || ($item['number']??null)!==$number) throw tracking_rejection($provider,$reply);
        $info=$item['track_info']??[];
        $status=$info['latest_status']['status']??'Pending';
        foreach (($info['tracking']['providers']??[]) as $leg) foreach (($leg['events']??[]) as $e) {
            $add($e['time_utc']??$e['time_iso']??'', $e['description']??'', $e['location']??'');
        }
        if (!$events && !empty($info['latest_event'])) {
            $e=$info['latest_event']; $add($e['time_utc']??$e['time_iso']??'', $e['description']??'', $e['location']??'');
        }
    } elseif ($provider==='51tracking') {
        $base='https://api.51tracking.com/v2/trackings/';
        $headers[]='Tracking-Api-Key: '.$secret['key'];
        $reply=$http($base.$code51.'/'.rawurlencode($number),$headers,null);
        if (in_array((int)($reply['meta']['code']??0),[4017,4031],true)) {
            $reg=$http($base.'post',$headers,json_encode(['tracking_number'=>$number,'carrier_code'=>$code51],JSON_THROW_ON_ERROR));
            if (in_array((int)($reg['meta']['code']??0),[200,201,4016],true)) return $pending;
            throw tracking_rejection($provider,$reg);
        }
        $data=$reply['data']??[];
        $item=$data['items'][0]??$data[0]??$data;
        if (($reply['meta']['code']??0)!=200 || ($item['tracking_number']??null)!==$number) throw tracking_rejection($provider,$reply);
        $status=$item['status']??'pending';
        foreach (['origin_info','destination_info'] as $leg) foreach (($item[$leg]['trackinfo']??[]) as $e) {
            $add($e['Date']??'', $e['StatusDescription']??'', $e['Details']??'');
        }
    } elseif ($provider==='kuaidi100') {
        $param=json_encode(['com'=>$code100,'num'=>$number],JSON_THROW_ON_ERROR);
        $body=http_build_query(['customer'=>$secret['customer'],'param'=>$param,'sign'=>strtoupper(md5($param.$secret['key'].$secret['customer']))]);
        $reply=$http('https://poll.kuaidi100.com/poll/query.do',['Content-Type: application/x-www-form-urlencoded'],$body);
        if (($reply['status']??0)!=200 || !isset($reply['data']) || !is_array($reply['data'])) throw tracking_rejection($provider,$reply);
        $states=['在途','揽收','疑难','已签收','退签','派件','退回','转投'];
        $status=$states[$reply['state']??'']??'运输中';
        foreach ($reply['data'] as $e) $add($e['ftime']??$e['time']??'', $e['context']??'', $e['areaName']??'');
    } else throw new InvalidArgumentException('请选择物流查询接口。');
    $labels=['pending'=>'等待物流商回传','notfound'=>'暂无轨迹','intransit'=>'运输中','transit'=>'运输中','delivered'=>'已签收','outfordelivery'=>'派送中','pickup'=>'待取件','availableforpickup'=>'待取件','exception'=>'运输异常','expired'=>'跟踪已过期'];
    $status=$labels[strtolower((string)$status)]??mb_substr((string)$status,0,64);
    usort($events,static fn($a,$b)=>strcmp($b['time'],$a['time']));
    return ['status'=>$status,'delivered'=>$status==='已签收','events'=>array_slice($events,0,100)];
}
