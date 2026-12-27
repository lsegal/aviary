# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.335'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.335/aviary_v1.0.335_darwin_arm64.tar.gz'
      sha256 '4878b2d73125875ee69893041051325022db3c4b95ffdc73b2da1549d6712488'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.335/aviary_v1.0.335_darwin_amd64.tar.gz'
      sha256 'aab4cd3549ba06223fb9e0ece37d3eff33b488bac1fe558f5866ab5208b114d6'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.335/aviary_v1.0.335_linux_arm64.tar.gz'
      sha256 '6302befd949760c0f94cc0910e9ad84b0af884377b110cd3f41ba24ff712a0e2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.335/aviary_v1.0.335_linux_amd64.tar.gz'
      sha256 'f9400e8ca1644254995d8c3fac104e5a37c5a0d8ffa6259b8dfeb9520a06e300'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
