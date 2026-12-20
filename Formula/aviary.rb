# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.247'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.247/aviary_v1.0.247_darwin_arm64.tar.gz'
      sha256 'bc9f23f6804d07c27b1be96e2ea7cba92aac55f85262f0a48f6efeba94c6dccd'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.247/aviary_v1.0.247_darwin_amd64.tar.gz'
      sha256 'ab821b11047f38cf3fc643be8da11c825a3713c2a4c9af750daf236fde580810'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.247/aviary_v1.0.247_linux_arm64.tar.gz'
      sha256 '4ab0dcde2fbb199485b32326d95361a8f928200328d7629eead6eb107b089be7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.247/aviary_v1.0.247_linux_amd64.tar.gz'
      sha256 '6b4b1621547394795eb0986e5143292646d1d5fdefe809870608bb7ca4966da0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
