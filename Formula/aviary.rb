# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.69'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.69/aviary_v1.0.69_darwin_arm64.tar.gz'
      sha256 'e09d6a4af880c8fe0e256bc5e4067a0160b46665ea0a1f4cd818b56aacf35ed0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.69/aviary_v1.0.69_darwin_amd64.tar.gz'
      sha256 '244718edc8933b3a29d6477e0ca389d438fd72c8aa4899cbd63a0bc308cf7779'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.69/aviary_v1.0.69_linux_arm64.tar.gz'
      sha256 'efa8e463e2e5d5529d63d8334d603f839ae1827df439d81ed6e15fd6635372cd'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.69/aviary_v1.0.69_linux_amd64.tar.gz'
      sha256 '87913dca4aea5652913320da6992475da088ff1110b12952d2a2612c8eff1241'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
