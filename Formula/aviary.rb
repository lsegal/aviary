# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.187'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.187/aviary_v1.0.187_darwin_arm64.tar.gz'
      sha256 '066126b42febda911fe6efa0562e6588c44f2c8144d39ffd27b23cf585fed8af'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.187/aviary_v1.0.187_darwin_amd64.tar.gz'
      sha256 '3db21da5e59e200127c262e363b437009b66278ad42eaebcd6cc581f814bdf94'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.187/aviary_v1.0.187_linux_arm64.tar.gz'
      sha256 '5a506a2a3973292672a7dd48fda28f8324ec41f6190e3bea2f7b018a51f6f38e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.187/aviary_v1.0.187_linux_amd64.tar.gz'
      sha256 'fd288da0417e7a1a48d634e6d2dff9921238c0f68fb892c09c95e4dce2f57208'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
