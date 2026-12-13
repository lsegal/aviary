# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.176'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.176/aviary_v1.0.176_darwin_arm64.tar.gz'
      sha256 'c66ef473d081d18ca19ab9e0cfcca96461111e6128b0fbb07429226440ff4c6c'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.176/aviary_v1.0.176_darwin_amd64.tar.gz'
      sha256 '89b8138f0f41acfbff5497ff70dbc2952441c415bd9ecd640119776a056948f0'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.176/aviary_v1.0.176_linux_arm64.tar.gz'
      sha256 'abfb76d743e96551176adbaba3cb89488791f3e123c56f32718addf872ca2ead'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.176/aviary_v1.0.176_linux_amd64.tar.gz'
      sha256 '47380bb94e5d6e24ded8bfb48b02aabb64fa1d9d3dbddb1288d5bc74d9ff8108'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
