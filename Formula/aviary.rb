# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.192'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.192/aviary_v1.0.192_darwin_arm64.tar.gz'
      sha256 '43373065ad12b068dd3b02463330ca64adbfeeeabe13e7cb41d8cd714b9d46b1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.192/aviary_v1.0.192_darwin_amd64.tar.gz'
      sha256 '69f9818a1abcce9465e90c38bcb10298c44f9e118f890c895522051b7b20edde'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.192/aviary_v1.0.192_linux_arm64.tar.gz'
      sha256 '5685e054e6a190868fa6e7423b76e3feb7f336c7e6f34121584006c776c17056'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.192/aviary_v1.0.192_linux_amd64.tar.gz'
      sha256 '50217236a43a9c0c7b816509b29b58843fcd8b2686c3348260d8520da97bcef8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
