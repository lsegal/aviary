# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.258'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.258/aviary_v1.0.258_darwin_arm64.tar.gz'
      sha256 '080fd0d59a14e642cb8b3f7522be7e11a7d068c044828ac6dd15b25fcb20550d'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.258/aviary_v1.0.258_darwin_amd64.tar.gz'
      sha256 '644cdb96cb770d0a6b73b0c6a51002aec1cec8c7d52477ceaaa45378607c5fc4'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.258/aviary_v1.0.258_linux_arm64.tar.gz'
      sha256 '050ef3f3450f4511a8d8dac5e5556b1057e5350b98d3d6db22cc75b24e7110f2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.258/aviary_v1.0.258_linux_amd64.tar.gz'
      sha256 '47227fa1784c18c5e771e7cd2a829acda7f3635c94e5c196085c3c39e0603ffa'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
