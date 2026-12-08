# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.115'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.115/aviary_v1.0.115_darwin_arm64.tar.gz'
      sha256 '577179559531a8ff9eccc1e4e99d8731028fd38960f02a52ccd6bd14b99fa6c3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.115/aviary_v1.0.115_darwin_amd64.tar.gz'
      sha256 '5d64a7dedd07d5b418b97812c1909daaffd4a2d3fe812de6ef87bb985071b982'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.115/aviary_v1.0.115_linux_arm64.tar.gz'
      sha256 '3c511007c7f5bb8a298d82dd77462c6d5439ecfd6851068fc6c93241f90d5244'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.115/aviary_v1.0.115_linux_amd64.tar.gz'
      sha256 '35eb9e47076339ef0ff35063d9788d74ffd9666d0286ad869dc917bc04fd1264'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
