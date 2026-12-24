# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.281'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.281/aviary_v1.0.281_darwin_arm64.tar.gz'
      sha256 'b2425c703215653a24f7adfcdb9cc54b0ee100756c41ef3f48685156c7c00499'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.281/aviary_v1.0.281_darwin_amd64.tar.gz'
      sha256 '0ab123579170c7b216d868a71862e828fa72c8ad757c2028d38272a84ab89a6a'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.281/aviary_v1.0.281_linux_arm64.tar.gz'
      sha256 'dc68dc06a5522d5f2b1bb2f465aff9b22a1849b1b14276c1eda6038cfbebe9f0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.281/aviary_v1.0.281_linux_amd64.tar.gz'
      sha256 '52e39453b1ff3c4137aed6d426507bd3378535a052285cbd9bfa0d6575dd9ce7'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
