# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.314'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.314/aviary_v1.0.314_darwin_arm64.tar.gz'
      sha256 '3b2ce99f63bfdb2145d51462e0aa29d87c68f4132afdcb5adeba4afa3d37510f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.314/aviary_v1.0.314_darwin_amd64.tar.gz'
      sha256 '895f9a36d425dbc73b60858746a6b37c274a5b837cbf57f49734a0e456db03ca'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.314/aviary_v1.0.314_linux_arm64.tar.gz'
      sha256 '818c3aa480a9bab0edce65799d78e8cd393d07ef14d91be319cc806b4eb72e4f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.314/aviary_v1.0.314_linux_amd64.tar.gz'
      sha256 'd4f0409aa903ca2951236b3c88d7678d571cc84e518d870f0c0a9d9a44d95b1c'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
