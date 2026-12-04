# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.76'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.76/aviary_v1.0.76_darwin_arm64.tar.gz'
      sha256 '21585c6951a5a63898d25c82d3c1bf133ee20718d82754c6aab3eba2d9c5439a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.76/aviary_v1.0.76_darwin_amd64.tar.gz'
      sha256 'c8dfd7226bbd93f9e40b59bd9318af2baed3ce93962f946732578e0111cb0545'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.76/aviary_v1.0.76_linux_arm64.tar.gz'
      sha256 'a03c0a8e1995f81f2f75b0074ff81279872c86d806f6436ab0c028d736fc321e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.76/aviary_v1.0.76_linux_amd64.tar.gz'
      sha256 'c78911d6e1b8b87dd7638c14f3e03cf15a592b12ae2158e030955346f3c32f6a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
